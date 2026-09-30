// Package tick is a small, tested periodic runner for background jobs such as
// reapers, pruners and refresh loops.
//
// It replaces the hand-written "ticker; select on ctx.Done and ticker.C; log
// the error" loop with one implementation that has precise, documented
// semantics:
//
//   - Cadence: a [time.Ticker] drives the loop, so the period does not drift
//     with the duration of the job (no time.Sleep).
//   - No overlap: runs are sequential. A run slower than the interval never
//     overlaps the next one; ticks that arrive meanwhile are dropped, exactly
//     like [time.Ticker] (at most one pending tick is kept, so a run that
//     overran starts again immediately and the cadence re-synchronizes).
//   - First run: after one interval, or immediately with [Config.RunImmediately].
//   - Errors: a failing run is logged and reported to [Config.OnError]; the loop
//     continues unless [Config.StopOnError] is set.
//   - Panics: recovered by default, logged with the stack and treated as a
//     failed run (see [PanicError]).
//   - Shutdown: canceling the context stops the loop. [Every] then returns nil
//     after the in-flight run has returned; the run's context is canceled too,
//     so the job should honor it.
package tick

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"runtime/debug"
	"time"
)

// defaultName is the job name used when [Config.Name] is empty.
const defaultName = "tick"

// Sentinel errors returned (wrapped) by [Config.Validate], [Every] and [Start].
var (
	// ErrInvalidInterval reports a zero or negative interval.
	ErrInvalidInterval = errors.New("tick: interval must be positive")
	// ErrInvalidConfig reports an invalid [Config] value.
	ErrInvalidConfig = errors.New("tick: invalid config")
	// ErrNilFunc reports a nil job function.
	ErrNilFunc = errors.New("tick: nil func")
)

// Config tunes a runner. The zero value is valid: no immediate run, no jitter,
// no timeout, panics recovered, errors logged and ignored, [SystemClock] and
// [slog.Default].
type Config struct {
	// Logger receives run failures (Error) and completions (Debug). Nil means
	// [slog.Default].
	Logger *slog.Logger
	// Clock is the time source. Nil means [SystemClock].
	Clock Clock
	// Rand returns a uniform value in [0, 1) used to pick the jitter delay. Nil
	// means math/rand/v2. Values outside [0, 1) are clamped. Inject it to make
	// jitter deterministic in tests.
	Rand func() float64
	// OnError is called after a failed run with the job name and the error. It
	// is not called for errors caused by the runner's own context being
	// canceled. It runs on the runner goroutine and must not block for long;
	// a panic in a hook is not recovered.
	OnError func(name string, err error)
	// OnRun is called after every run, successful or not, with the job name, the
	// measured duration (by [Clock.Now]) and the run's error (nil on success).
	// It is the metrics hook. The same constraints as OnError apply.
	OnRun func(name string, d time.Duration, err error)
	// Name labels the job in logs and hooks. Empty means "tick".
	Name string
	// Jitter, when positive, delays every run (the immediate one included) by a
	// random duration in [0, Jitter) after its tick, spreading replicas that
	// share a schedule. It must be smaller than the interval. The ticker
	// cadence itself is not shifted, so jitter does not accumulate.
	Jitter time.Duration
	// Timeout, when positive, bounds every run through [context.WithTimeout].
	// A run that exceeds it fails with [context.DeadlineExceeded] as seen by
	// the job; the runner cannot abort a job that ignores its context.
	Timeout time.Duration
	// RunImmediately runs the job once as soon as the runner starts, then on
	// every tick. The ticker starts before that run, so a long first run
	// drops ticks rather than delaying the schedule.
	RunImmediately bool
	// StopOnError ends the loop after the first failed run and makes [Every]
	// return that error (wrapped, with the job name). Default: log and continue.
	StopOnError bool
	// DisableRecover lets a panic in the job propagate instead of recovering it.
	// By default panics are recovered, logged with their stack via slog and
	// reported as a failed run carrying a [*PanicError].
	DisableRecover bool
}

// PanicError is the error reported for a run whose job panicked and was
// recovered.
type PanicError struct {
	// Value is the value passed to panic.
	Value any
	// Stack is the goroutine stack captured at the panic.
	Stack []byte
}

// loop holds the resolved configuration of one runner.
type loop struct {
	clock  Clock
	fn     func(context.Context) error
	logger *slog.Logger
	rand   func() float64
	name   string
	cfg    Config
}

// Validate reports whether the configuration is usable with the given
// interval. It returns an error wrapping [ErrInvalidInterval] for a
// non-positive interval and [ErrInvalidConfig] for a negative Jitter or
// Timeout, or a Jitter that is not smaller than the interval.
func (c Config) Validate(interval time.Duration) error {
	switch {
	case interval <= 0:
		return fmt.Errorf("%w: got %s", ErrInvalidInterval, interval)
	case c.Jitter < 0:
		return fmt.Errorf("%w: negative jitter %s", ErrInvalidConfig, c.Jitter)
	case c.Timeout < 0:
		return fmt.Errorf("%w: negative timeout %s", ErrInvalidConfig, c.Timeout)
	case c.Jitter >= interval:
		return fmt.Errorf("%w: jitter %s must be smaller than interval %s", ErrInvalidConfig, c.Jitter, interval)
	}
	return nil
}

// Error implements error.
func (p *PanicError) Error() string { return fmt.Sprintf("tick: job panicked: %v", p.Value) }

// Unwrap returns the panic value when it is itself an error.
func (p *PanicError) Unwrap() error {
	err, _ := p.Value.(error)
	return err
}

// Every runs fn every interval until ctx is done. It blocks, which makes it
// suitable for an errgroup or a dedicated goroutine.
//
// Every returns nil when ctx is canceled (after the in-flight run returned):
// cancellation is the normal way to stop, and returning ctx.Err() would make
// errgroup report context.Canceled on every clean shutdown. It returns an
// error wrapping [ErrInvalidInterval], [ErrInvalidConfig] or [ErrNilFunc] for
// bad arguments (before running anything), and, with [Config.StopOnError], the
// first run error wrapped with the job name.
//
// fn receives a context derived from ctx (with [Config.Timeout] applied). Runs
// never overlap.
func Every(ctx context.Context, interval time.Duration, cfg Config, fn func(context.Context) error) error {
	if err := cfg.Validate(interval); err != nil {
		return err
	}
	if fn == nil {
		return ErrNilFunc
	}
	l := newLoop(cfg, fn)

	ticker := l.clock.NewTicker(interval)
	defer ticker.Stop()

	if cfg.RunImmediately {
		if err := l.step(ctx); err != nil {
			return err
		}
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C():
			if err := l.step(ctx); err != nil {
				return err
			}
		}
	}
}

func newLoop(cfg Config, fn func(context.Context) error) *loop {
	l := &loop{fn: fn, clock: cfg.Clock, rand: cfg.Rand, logger: cfg.Logger, cfg: cfg, name: cfg.Name}
	if l.clock == nil {
		l.clock = SystemClock{}
	}
	if l.rand == nil {
		l.rand = rand.Float64
	}
	if l.logger == nil {
		l.logger = slog.Default()
	}
	if l.name == "" {
		l.name = defaultName
	}
	return l
}

// step performs one tick: jitter, then the run. It returns a non-nil error only
// when the loop must stop because of a failed run (StopOnError).
func (l *loop) step(ctx context.Context) error {
	if !l.ready(ctx) {
		return nil
	}
	err := l.run(ctx)
	if err != nil && l.cfg.StopOnError {
		return fmt.Errorf("tick %s: %w", l.name, err)
	}
	return nil
}

// ready reports whether the run may proceed: ctx is live before and after the
// jitter delay.
func (l *loop) ready(ctx context.Context) bool {
	return ctx.Err() == nil && l.sleepJitter(ctx) && ctx.Err() == nil
}

// sleepJitter waits for the random jitter delay. It returns false when ctx
// finished first.
func (l *loop) sleepJitter(ctx context.Context) bool {
	if l.cfg.Jitter <= 0 {
		return true
	}
	d := l.jitterDelay()
	if d <= 0 {
		return true
	}
	timer := l.clock.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C():
		return true
	}
}

// jitterDelay draws a delay in [0, Jitter).
func (l *loop) jitterDelay() time.Duration {
	d := time.Duration(l.rand() * float64(l.cfg.Jitter))
	return min(max(d, 0), l.cfg.Jitter-1)
}

// run executes the job once and reports the outcome. It returns the job's
// error when it counts as a failure, nil otherwise.
func (l *loop) run(parent context.Context) error {
	ctx := parent
	if l.cfg.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(parent, l.cfg.Timeout)
		defer cancel()
	}

	start := l.clock.Now()
	err := l.call(ctx)
	d := l.clock.Now().Sub(start)

	// A run interrupted by the runner's own cancellation is a shutdown, not a
	// failure: it is reported to OnRun but neither logged nor sent to OnError.
	failed := err != nil && (parent.Err() == nil || !errors.Is(err, parent.Err()))
	switch {
	case failed:
		l.logFailure(err, d)
		if l.cfg.OnError != nil {
			l.cfg.OnError(l.name, err)
		}
	case err == nil:
		l.logger.Debug("tick run completed", "job", l.name, "duration", d)
	}
	if l.cfg.OnRun != nil {
		l.cfg.OnRun(l.name, d, err)
	}
	if !failed {
		return nil
	}
	return err
}

func (l *loop) logFailure(err error, d time.Duration) {
	if pe, ok := errors.AsType[*PanicError](err); ok {
		l.logger.Error("tick run panicked",
			"job", l.name, "duration", d, "panic", fmt.Sprint(pe.Value), "stack", string(pe.Stack))
		return
	}
	l.logger.Error("tick run failed", "job", l.name, "duration", d, "error", err)
}

// call invokes the job, converting a panic into a [*PanicError] unless
// recovery is disabled.
func (l *loop) call(ctx context.Context) (err error) {
	if !l.cfg.DisableRecover {
		defer func() {
			if r := recover(); r != nil {
				err = &PanicError{Value: r, Stack: debug.Stack()}
			}
		}()
	}
	return l.fn(ctx)
}
