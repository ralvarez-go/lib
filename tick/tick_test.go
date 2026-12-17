package tick_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.ralva.dev/lib/tick"
)

var errBoom = errors.New("boom")

// syncBuffer is a goroutine-safe log sink.
type syncBuffer struct {
	buf bytes.Buffer
	mu  sync.Mutex
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p) //nolint:wrapcheck // test sink
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func testLogger() (*slog.Logger, *syncBuffer) {
	var sb syncBuffer
	return slog.New(slog.NewTextHandler(&sb, &slog.HandlerOptions{Level: slog.LevelDebug})), &sb
}

// start runs Every in a goroutine and returns the channel carrying its result.
func start(ctx context.Context, interval time.Duration, cfg tick.Config, fn func(context.Context) error) <-chan error {
	out := make(chan error, 1)
	go func() { out <- tick.Every(ctx, interval, cfg, fn) }()
	return out
}

func recv[T any](tb testing.TB, ch <-chan T) T {
	tb.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(wait):
		tb.Fatal("timed out waiting for channel")
		var zero T
		return zero
	}
}

func noneWithin[T any](tb testing.TB, ch <-chan T) {
	tb.Helper()
	select {
	case <-ch:
		tb.Fatal("unexpected event")
	case <-time.After(30 * time.Millisecond):
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		want     error
		name     string
		cfg      tick.Config
		interval time.Duration
	}{
		{nil, "ok", tick.Config{}, time.Second},
		{nil, "ok with jitter and timeout", tick.Config{Jitter: time.Second, Timeout: time.Hour}, time.Minute},
		{tick.ErrInvalidInterval, "zero interval", tick.Config{}, 0},
		{tick.ErrInvalidInterval, "negative interval", tick.Config{}, -time.Second},
		{tick.ErrInvalidConfig, "negative jitter", tick.Config{Jitter: -1}, time.Second},
		{tick.ErrInvalidConfig, "negative timeout", tick.Config{Timeout: -1}, time.Second},
		{tick.ErrInvalidConfig, "jitter equals interval", tick.Config{Jitter: time.Second}, time.Second},
		{tick.ErrInvalidConfig, "jitter above interval", tick.Config{Jitter: time.Minute}, time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.cfg.Validate(tt.interval)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Validate = %v, want %v", err, tt.want)
			}
			if tt.want == nil {
				return
			}
			ran := false
			got := tick.Every(t.Context(), tt.interval, tt.cfg, func(context.Context) error { ran = true; return nil })
			if !errors.Is(got, tt.want) || ran {
				t.Fatalf("Every = %v (ran=%v), want %v without running", got, ran, tt.want)
			}
			r, got := tick.Start(t.Context(), tt.interval, tt.cfg, func(context.Context) error { return nil })
			if !errors.Is(got, tt.want) || r != nil {
				t.Fatalf("Start = %v, %v; want nil runner and %v", r, got, tt.want)
			}
		})
	}
}

func TestNilFunc(t *testing.T) {
	t.Parallel()
	if err := tick.Every(t.Context(), time.Second, tick.Config{}, nil); !errors.Is(err, tick.ErrNilFunc) {
		t.Fatalf("Every = %v, want ErrNilFunc", err)
	}
	if _, err := tick.Start(t.Context(), time.Second, tick.Config{}, nil); !errors.Is(err, tick.ErrNilFunc) {
		t.Fatalf("Start = %v, want ErrNilFunc", err)
	}
}

func TestRunsOnEveryTickAndReturnsNilOnCancel(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ran := make(chan struct{}, 8)
	done := start(ctx, time.Minute, tick.Config{Clock: clk}, func(context.Context) error {
		ran <- struct{}{}
		return nil
	})
	tk := clk.ticker(t)
	if tk.d != time.Minute {
		t.Fatalf("ticker period = %s", tk.d)
	}
	noneWithin(t, ran) // not run before the first tick
	for range 3 {
		tk.fire()
		recv(t, ran)
	}
	cancel()
	if err := recv(t, done); err != nil {
		t.Fatalf("Every = %v, want nil on cancellation", err)
	}
	if !tk.stopped.Load() {
		t.Fatal("ticker not stopped")
	}
}

func TestRunImmediately(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ran := make(chan struct{}, 8)
	done := start(ctx, time.Hour, tick.Config{Clock: clk, RunImmediately: true}, func(context.Context) error {
		ran <- struct{}{}
		return nil
	})
	tk := clk.ticker(t)
	recv(t, ran) // immediate run, no tick fired
	noneWithin(t, ran)
	tk.fire()
	recv(t, ran)
	cancel()
	recv(t, done)
}

func TestRunsNeverOverlapAndTicksAreDropped(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var inFlight, maxInFlight, runs atomic.Int32
	started := make(chan struct{}, 16)
	release := make(chan struct{})
	done := start(ctx, time.Second, tick.Config{Clock: clk}, func(context.Context) error {
		n := inFlight.Add(1)
		maxInFlight.Store(max(maxInFlight.Load(), n))
		runs.Add(1)
		started <- struct{}{}
		<-release
		inFlight.Add(-1)
		return nil
	})
	tk := clk.ticker(t)
	tk.fire()
	recv(t, started)
	for range 10 { // ticks during a slow run: one is kept pending, the rest dropped
		tk.fire()
	}
	release <- struct{}{}
	recv(t, started) // the single pending tick runs next
	noneWithin(t, started)
	release <- struct{}{}
	cancel()
	recv(t, done)
	if got := maxInFlight.Load(); got != 1 {
		t.Fatalf("max concurrent runs = %d, want 1", got)
	}
	if got := runs.Load(); got != 2 {
		t.Fatalf("runs = %d, want 2 (dropped ticks must not queue)", got)
	}
}

func TestErrorIsLoggedReportedAndLoopContinues(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	logger, logs := testLogger()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	type report struct {
		err  error
		name string
	}
	errs := make(chan report, 4)
	runs := make(chan error, 4)
	var n atomic.Int32
	done := start(ctx, time.Second, tick.Config{
		Clock: clk, Logger: logger, Name: "reaper",
		OnError: func(name string, err error) { errs <- report{err, name} },
		OnRun:   func(_ string, _ time.Duration, err error) { runs <- err },
	}, func(context.Context) error {
		if n.Add(1) == 1 {
			return errBoom
		}
		return nil
	})
	tk := clk.ticker(t)
	tk.fire()
	if r := recv(t, errs); r.name != "reaper" || !errors.Is(r.err, errBoom) {
		t.Fatalf("OnError = %+v", r)
	}
	if err := recv(t, runs); !errors.Is(err, errBoom) {
		t.Fatalf("OnRun err = %v", err)
	}
	tk.fire()
	if err := recv(t, runs); err != nil {
		t.Fatalf("second OnRun err = %v", err)
	}
	noneWithin(t, errs)
	cancel()
	if err := recv(t, done); err != nil {
		t.Fatalf("Every = %v, want nil (errors are not fatal by default)", err)
	}
	out := logs.String()
	if !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "job=reaper") || !strings.Contains(out, "boom") {
		t.Fatalf("missing error log: %s", out)
	}
	if !strings.Contains(out, "level=DEBUG") {
		t.Fatalf("missing completion log: %s", out)
	}
}

func TestStopOnError(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	logger, _ := testLogger()
	var runs atomic.Int32
	done := start(t.Context(), time.Second, tick.Config{Clock: clk, Logger: logger, Name: "pruner", StopOnError: true},
		func(context.Context) error {
			runs.Add(1)
			return errBoom
		})
	clk.ticker(t).fire()
	err := recv(t, done)
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "pruner") {
		t.Fatalf("Every = %v, want wrapped boom with job name", err)
	}
	if runs.Load() != 1 {
		t.Fatalf("runs = %d", runs.Load())
	}
}

func TestStopOnErrorImmediate(t *testing.T) {
	t.Parallel()
	logger, _ := testLogger()
	cfg := tick.Config{Clock: newFakeClock(), Logger: logger, RunImmediately: true, StopOnError: true}
	err := tick.Every(t.Context(), time.Hour, cfg, func(context.Context) error { return errBoom })
	if !errors.Is(err, errBoom) {
		t.Fatalf("Every = %v", err)
	}
}

func TestPanicIsRecovered(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	logger, logs := testLogger()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	errs := make(chan error, 4)
	var n atomic.Int32
	ran := make(chan struct{}, 4)
	cfg := tick.Config{Clock: clk, Logger: logger, OnError: func(_ string, err error) { errs <- err }}
	done := start(ctx, time.Second, cfg,
		func(context.Context) error {
			defer func() { ran <- struct{}{} }()
			if n.Add(1) == 1 {
				panic("kaboom")
			}
			return nil
		})
	tk := clk.ticker(t)
	tk.fire()
	err := recv(t, errs)
	pe, ok := errors.AsType[*tick.PanicError](err)
	if !ok || pe.Value != "kaboom" || !strings.Contains(string(pe.Stack), "TestPanicIsRecovered") {
		t.Fatalf("OnError = %v (%+v)", err, pe)
	}
	recv(t, ran)
	tk.fire() // loop survived
	recv(t, ran)
	cancel()
	recv(t, done)
	if out := logs.String(); !strings.Contains(out, "kaboom") || !strings.Contains(out, "stack=") {
		t.Fatalf("panic not logged with stack: %s", out)
	}
}

func TestPanicErrorUnwrapsErrorValues(t *testing.T) {
	t.Parallel()
	logger, _ := testLogger()
	err := tick.Every(
		t.Context(),
		time.Hour,
		tick.Config{Clock: newFakeClock(), Logger: logger, RunImmediately: true, StopOnError: true},
		func(context.Context) error { panic(errBoom) },
	)
	if !errors.Is(err, errBoom) {
		t.Fatalf("Every = %v, want to unwrap panic(error)", err)
	}
	var pe *tick.PanicError
	if !errors.As(err, &pe) || !strings.Contains(pe.Error(), "boom") {
		t.Fatalf("not a PanicError: %v", err)
	}
}

func TestDisableRecoverPropagatesPanic(t *testing.T) {
	t.Parallel()
	got := make(chan any, 1)
	go func() {
		defer func() { got <- recover() }()
		_ = tick.Every(
			t.Context(),
			time.Hour,
			tick.Config{Clock: newFakeClock(), RunImmediately: true, DisableRecover: true},
			func(context.Context) error { panic("loud") },
		)
	}()
	if v := recv(t, got); v != "loud" {
		t.Fatalf("recovered %v, want the job's panic", v)
	}
}

func TestCancellationReachesJobAndIsNotAFailure(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	logger, logs := testLogger()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started := make(chan struct{})
	onRun := make(chan error, 1)
	var onErrorCalls atomic.Int32
	done := start(ctx, time.Second, tick.Config{
		Clock: clk, Logger: logger,
		OnError: func(string, error) { onErrorCalls.Add(1) },
		OnRun:   func(_ string, _ time.Duration, err error) { onRun <- err },
	}, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	clk.ticker(t).fire()
	recv(t, started)
	cancel()
	if err := recv(t, done); err != nil {
		t.Fatalf("Every = %v, want nil", err)
	}
	if err := recv(t, onRun); !errors.Is(err, context.Canceled) {
		t.Fatalf("OnRun err = %v, want context.Canceled", err)
	}
	if onErrorCalls.Load() != 0 || strings.Contains(logs.String(), "level=ERROR") {
		t.Fatalf("cancellation reported as failure: %s", logs.String())
	}
}

func TestStopOnErrorIgnoresCancellation(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started := make(chan struct{})
	done := start(ctx, time.Second, tick.Config{Clock: clk, StopOnError: true}, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	clk.ticker(t).fire()
	recv(t, started)
	cancel()
	if err := recv(t, done); err != nil {
		t.Fatalf("Every = %v, want nil", err)
	}
}

func TestTimeoutBoundsEachRun(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	logger, _ := testLogger()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	errs := make(chan error, 1)
	var hadDeadline atomic.Bool
	done := start(ctx, time.Second, tick.Config{
		Clock: clk, Logger: logger, Timeout: 20 * time.Millisecond,
		OnError: func(_ string, err error) { errs <- err },
	}, func(ctx context.Context) error {
		_, ok := ctx.Deadline()
		hadDeadline.Store(ok)
		<-ctx.Done()
		return ctx.Err()
	})
	clk.ticker(t).fire()
	if err := recv(t, errs); !errors.Is(err, context.DeadlineExceeded) || !hadDeadline.Load() {
		t.Fatalf("OnError = %v (deadline=%v)", err, hadDeadline.Load())
	}
	cancel()
	recv(t, done)
}

func TestNoTimeoutMeansNoDeadline(t *testing.T) {
	t.Parallel()
	var hasDeadline atomic.Bool
	_ = tick.Every(t.Context(), time.Hour, tick.Config{Clock: newFakeClock(), RunImmediately: true, StopOnError: true},
		func(ctx context.Context) error {
			_, ok := ctx.Deadline()
			hasDeadline.Store(ok)
			return errBoom
		})
	if hasDeadline.Load() {
		t.Fatal("unexpected deadline")
	}
}

func TestOnRunMeasuresDurationWithClock(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	got := make(chan time.Duration, 1)
	var gotName atomic.Value
	done := start(ctx, time.Second, tick.Config{
		Clock: clk,
		OnRun: func(name string, d time.Duration, _ error) { gotName.Store(name); got <- d },
	}, func(context.Context) error {
		clk.advance(1500 * time.Millisecond)
		return nil
	})
	clk.ticker(t).fire()
	if d := recv(t, got); d != 1500*time.Millisecond {
		t.Fatalf("duration = %s", d)
	}
	if gotName.Load() != "tick" {
		t.Fatalf("default name = %v", gotName.Load())
	}
	cancel()
	recv(t, done)
}

func TestJitterDelaysRunWithinBounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		draw float64
		want time.Duration
		skip bool
	}{
		{"half", 0.5, 5 * time.Second, false},
		{"zero draw skips the timer", 0, 0, true},
		{"negative draw clamps to zero", -3, 0, true},
		{"one clamps below jitter", 1, 10*time.Second - 1, false},
		{"above one clamps below jitter", 7, 10*time.Second - 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			clk := newFakeClock()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ran := make(chan struct{}, 2)
			done := start(
				ctx,
				time.Minute,
				tick.Config{Clock: clk, Jitter: 10 * time.Second, Rand: func() float64 { return tt.draw }},
				func(context.Context) error { ran <- struct{}{}; return nil },
			)
			tk := clk.ticker(t)
			tk.fire()
			if tt.skip {
				recv(t, ran)
			} else {
				tm := clk.timer(t)
				if tm.d != tt.want {
					t.Fatalf("jitter delay = %s, want %s", tm.d, tt.want)
				}
				noneWithin(t, ran) // held back until the jitter elapses
				tm.fire()
				recv(t, ran)
				if !tm.stopped.Load() {
					t.Fatal("timer not stopped")
				}
			}
			cancel()
			recv(t, done)
		})
	}
}

func TestJitterAppliesToImmediateRun(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ran := make(chan struct{}, 1)
	done := start(
		ctx,
		time.Minute,
		tick.Config{Clock: clk, RunImmediately: true, Jitter: time.Second, Rand: func() float64 { return 0.25 }},
		func(context.Context) error { ran <- struct{}{}; return nil },
	)
	clk.ticker(t)
	tm := clk.timer(t)
	if tm.d != 250*time.Millisecond {
		t.Fatalf("delay = %s", tm.d)
	}
	noneWithin(t, ran)
	tm.fire()
	recv(t, ran)
	cancel()
	recv(t, done)
}

func TestCancelDuringJitterSkipsRun(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var runs atomic.Int32
	done := start(ctx, time.Minute, tick.Config{Clock: clk, Jitter: time.Second, Rand: func() float64 { return 0.5 }},
		func(context.Context) error { runs.Add(1); return nil })
	clk.ticker(t).fire()
	tm := clk.timer(t)
	cancel()
	if err := recv(t, done); err != nil {
		t.Fatalf("Every = %v", err)
	}
	if runs.Load() != 0 || !tm.stopped.Load() {
		t.Fatalf("runs=%d stopped=%v, want the jittered run skipped", runs.Load(), tm.stopped.Load())
	}
}

func TestCancelledBeforeStartRunsNothing(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var runs atomic.Int32
	err := tick.Every(ctx, time.Hour, tick.Config{Clock: newFakeClock(), RunImmediately: true},
		func(context.Context) error { runs.Add(1); return nil })
	if err != nil || runs.Load() != 0 {
		t.Fatalf("Every = %v, runs = %d", err, runs.Load())
	}
}

func TestSystemClockTicksWithoutDrift(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var runs atomic.Int32
	done := start(ctx, 10*time.Millisecond, tick.Config{RunImmediately: true}, func(context.Context) error {
		runs.Add(1)
		return nil
	})
	deadline := time.After(wait)
	for runs.Load() < 4 {
		select {
		case <-deadline:
			t.Fatalf("only %d runs with the system clock", runs.Load())
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	recv(t, done)
}

func TestSystemClockJitterAndNilLogger(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ran := make(chan struct{}, 1)
	done := start(ctx, 20*time.Millisecond, tick.Config{RunImmediately: true, Jitter: 5 * time.Millisecond},
		func(context.Context) error {
			select {
			case ran <- struct{}{}:
			default:
			}
			return nil
		})
	recv(t, ran)
	cancel()
	recv(t, done)
}

func TestRunnerStopWaitsForInFlightRun(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	started := make(chan struct{})
	release := make(chan struct{})
	var finished atomic.Bool
	r, err := tick.Start(t.Context(), time.Second, tick.Config{Clock: clk}, func(ctx context.Context) error {
		close(started)
		<-ctx.Done() // Stop cancels the run's context
		<-release
		finished.Store(true)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	clk.ticker(t).fire()
	recv(t, started)

	stopped := make(chan error, 1)
	go func() { stopped <- r.Stop(context.Background()) }()
	noneWithin(t, stopped) // Stop must not return while the run is in flight
	select {
	case <-r.Done():
		t.Fatal("Done closed while a run is in flight")
	default:
	}
	close(release)
	if err := recv(t, stopped); err != nil {
		t.Fatalf("Stop = %v", err)
	}
	if !finished.Load() {
		t.Fatal("Stop returned before the run finished")
	}
	recv(t, r.Done())
	if err := r.Stop(context.Background()); err != nil { // idempotent
		t.Fatalf("second Stop = %v", err)
	}
}

func TestRunnerStopHonoursItsContext(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	started := make(chan struct{})
	release := make(chan struct{})
	r, err := tick.Start(t.Context(), time.Second, tick.Config{Clock: clk}, func(context.Context) error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	clk.ticker(t).fire()
	recv(t, started)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := r.Stop(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Stop = %v, want deadline exceeded", err)
	}
	close(release)
	recv(t, r.Done())
}

func TestRunnerStopWhenIdle(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	r, err := tick.Start(t.Context(), time.Second, tick.Config{Clock: clk}, func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	tk := clk.ticker(t)
	if err := r.Stop(context.Background()); err != nil {
		t.Fatalf("Stop = %v", err)
	}
	if !tk.stopped.Load() {
		t.Fatal("ticker not stopped")
	}
}

func TestRunnerEndsOnStopOnError(t *testing.T) {
	t.Parallel()
	clk := newFakeClock()
	logger, _ := testLogger()
	r, err := tick.Start(t.Context(), time.Second, tick.Config{Clock: clk, Logger: logger, StopOnError: true},
		func(context.Context) error { return errBoom })
	if err != nil {
		t.Fatal(err)
	}
	clk.ticker(t).fire()
	recv(t, r.Done())
	if err := r.Err(); !errors.Is(err, errBoom) {
		t.Fatalf("Err = %v", err)
	}
	if err := r.Stop(context.Background()); !errors.Is(err, errBoom) {
		t.Fatalf("Stop = %v", err)
	}
}

func TestRunnerStopsWithParentContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	r, err := tick.Start(
		ctx,
		time.Second,
		tick.Config{Clock: newFakeClock()},
		func(context.Context) error { return nil },
	)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	recv(t, r.Done())
	if err := r.Err(); err != nil {
		t.Fatalf("Err = %v", err)
	}
}

// TestNoGoroutineLeak runs serially (before parallel tests resume) so the
// goroutine count is not perturbed by other tests.
//
//nolint:paralleltest // goroutine counting must not race other tests.
func TestNoGoroutineLeak(t *testing.T) {
	before := runtime.NumGoroutine()
	for range 20 {
		ran := make(chan struct{}, 1)
		r, err := tick.Start(
			context.Background(),
			time.Millisecond,
			tick.Config{RunImmediately: true, Jitter: 500 * time.Microsecond},
			func(ctx context.Context) error {
				select {
				case ran <- struct{}{}:
				default:
				}
				return nil
			},
		)
		if err != nil {
			t.Fatal(err)
		}
		// Wait for the ticker to actually run instead of assuming it within a
		// fixed delay; the deadline only bounds a hang.
		select {
		case <-ran:
		case <-time.After(wait):
			t.Fatal("ticker never ran")
		}
		if err := r.Stop(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := start(ctx, time.Millisecond, tick.Config{}, func(context.Context) error { return nil })
	cancel()
	recv(t, done)

	awaitGoroutineDrain(before, wait)
	if after := runtime.NumGoroutine(); after > before {
		t.Fatalf("goroutines leaked: before=%d after=%d", before, after)
	}
}

// awaitGoroutineDrain polls until the goroutine count is back to before,
// bounded by wait; the deadline only bounds a hang.
func awaitGoroutineDrain(before int, wait time.Duration) {
	deadline := time.Now().Add(wait)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}
