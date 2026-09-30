// Package supervise keeps long-running functions alive: it restarts them
// when they fail or panic, backs off between restarts, resets the backoff once
// a run has been healthy, and gives up when they keep crashing.
package supervise

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/ralvarezdev/resilience/backoff"
)

// ErrRestartBudget is wrapped by the error [Run] returns when the function
// needed more than Config.MaxRestarts restarts inside Config.RestartWindow.
var ErrRestartBudget = errors.New("supervise: restart budget exhausted")

// Config tunes [Run] and [Group]. The zero value restarts on failure forever
// with the [backoff.Default] strategy, never resets the backoff and treats a
// clean exit as final.
type Config struct {
	// Backoff computes the wait before each restart. Nil selects
	// [backoff.Default].
	Backoff backoff.Strategy

	// Logger receives restart and panic records. Nil selects slog.Default().
	Logger *slog.Logger

	// OnRestart, when set, is called before each restart wait with the name,
	// the 1-based restart count, the error that ended the run (nil after a
	// clean exit with RestartOnExit) and the delay about to be slept.
	OnRestart func(name string, restart int, err error, delay time.Duration)

	// Now returns the current time. Nil uses time.Now. Inject a fake in tests.
	Now func() time.Time

	// Sleep waits for d or until ctx ends, returning ctx's error in the
	// latter case. Nil uses a timer. Inject a fake in tests.
	Sleep func(ctx context.Context, d time.Duration) error

	// HealthyAfter, when positive, resets the backoff after a run that lasted
	// at least this long, so a function that crashes once a day restarts
	// quickly while one that crashes on startup backs off.
	HealthyAfter time.Duration

	// RestartWindow is the period the MaxRestarts budget is counted over.
	// Zero counts restarts over the whole lifetime of the supervisor.
	RestartWindow time.Duration

	// MaxRestarts is how many restarts are allowed inside RestartWindow. One
	// more makes [Run] give up. Zero means unlimited.
	MaxRestarts int

	// RestartOnExit restarts the function after a clean (nil) return too. By
	// default a nil return ends supervision with a nil error.
	RestartOnExit bool
}

// PanicError is the error a recovered panic is turned into. Unwrap exposes
// the panic value when it is itself an error.
type PanicError struct {
	// Value is the value passed to panic.
	Value any

	// Stack is the goroutine stack at the time of the panic.
	Stack []byte
}

// Error implements error.
func (p *PanicError) Error() string {
	return fmt.Sprintf("supervise: panic: %v", p.Value)
}

// Unwrap returns the panic value if it is an error.
func (p *PanicError) Unwrap() error {
	if err, ok := p.Value.(error); ok {
		return err
	}
	return nil
}

// Run calls run, and calls it again when it returns an error or panics,
// until one of these happens:
//
//   - ctx ends: Run returns nil (context cancellation is the normal way to
//     stop a supervisor, not a failure);
//   - run returns nil and cfg.RestartOnExit is false: Run returns nil;
//   - the restart budget is exhausted: Run returns an error wrapping
//     [ErrRestartBudget] and the last error from run.
//
// A panic in run is recovered, logged with its stack and treated as a failure
// whose error is a [*PanicError]. name identifies the function in logs and
// hooks.
func Run(ctx context.Context, name string, run func(ctx context.Context) error, cfg Config) error {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	sleep := cfg.Sleep
	if sleep == nil {
		sleep = sleepContext
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	bo := backoff.New(cfg.Backoff)

	var restartTimes []time.Time
	restarts := 0
	for {
		if ended(ctx) {
			return nil
		}

		started := now()
		err := protect(ctx, logger, name, run)
		finished := now()

		if ended(ctx) {
			return nil
		}
		if err == nil && !cfg.RestartOnExit {
			return nil
		}
		if cfg.HealthyAfter > 0 && finished.Sub(started) >= cfg.HealthyAfter {
			bo.Reset()
		}

		if cfg.MaxRestarts > 0 {
			restartTimes = prune(restartTimes, finished, cfg.RestartWindow)
			if len(restartTimes) >= cfg.MaxRestarts {
				return budgetError(name, cfg, err)
			}
			restartTimes = append(restartTimes, finished)
		}

		restarts++
		delay := bo.Next()
		logger.Warn("supervised function stopped; restarting",
			"name", name, "restart", restarts, "delay", delay, "error", err)
		if cfg.OnRestart != nil {
			cfg.OnRestart(name, restarts, err, delay)
		}
		// A sleep error means ctx ended; the check at the top of the loop
		// then returns nil.
		_ = sleep(ctx, delay)
	}
}

// protect calls run and converts a panic into a [*PanicError].
func protect(ctx context.Context, logger *slog.Logger, name string, run func(ctx context.Context) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			pe := &PanicError{Value: r, Stack: debug.Stack()}
			logger.Error("supervised function panicked",
				"name", name, "panic", fmt.Sprint(r), "stack", string(pe.Stack))
			err = pe
		}
	}()
	return run(ctx)
}

// prune drops restarts older than window (all are kept when window <= 0).
func prune(times []time.Time, now time.Time, window time.Duration) []time.Time {
	if window <= 0 {
		return times
	}
	kept := times[:0]
	for _, t := range times {
		if now.Sub(t) < window {
			kept = append(kept, t)
		}
	}
	return kept
}

func ended(ctx context.Context) bool { return ctx.Err() != nil }

func budgetError(name string, cfg Config, last error) error {
	scope := "in total"
	if cfg.RestartWindow > 0 {
		scope = "within " + cfg.RestartWindow.String()
	}
	if last == nil {
		return fmt.Errorf("%w: %s restarted %d times %s", ErrRestartBudget, name, cfg.MaxRestarts, scope)
	}
	return fmt.Errorf("%w: %s restarted %d times %s: %w", ErrRestartBudget, name, cfg.MaxRestarts, scope, last)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err() //nolint:wrapcheck // only tested for non-nil by Run
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // only tested for non-nil by Run
	case <-t.C:
		return nil
	}
}
