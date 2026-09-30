package supervise_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ralvarezdev/resilience/backoff"
	"github.com/ralvarezdev/resilience/supervise"
)

var errBoom = errors.New("boom")

// fakeClock is a manual clock: Sleep advances it and records the delay.
type fakeClock struct {
	t      time.Time
	delays []time.Duration
	mu     sync.Mutex
}

func newClock() *fakeClock { return &fakeClock{t: time.Unix(1_000_000, 0)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("fake sleep: %w", err)
	}
	c.mu.Lock()
	c.delays = append(c.delays, d)
	c.t = c.t.Add(d)
	c.mu.Unlock()
	return nil
}

func (c *fakeClock) Delays() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.delays...)
}

func quiet(c *fakeClock) supervise.Config {
	return supervise.Config{
		Backoff: backoff.Exponential{Initial: time.Second, Max: 8 * time.Second},
		Logger:  slog.New(slog.DiscardHandler),
		Now:     c.Now,
		Sleep:   c.Sleep,
	}
}

func seconds(ns ...int) []time.Duration {
	out := make([]time.Duration, len(ns))
	for i, n := range ns {
		out[i] = time.Duration(n) * time.Second
	}
	return out
}

func equal(a, b []time.Duration) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRunCleanExitStops(t *testing.T) {
	t.Parallel()
	c := newClock()
	calls := 0
	err := supervise.Run(t.Context(), "svc", func(context.Context) error { calls++; return nil }, quiet(c))
	if err != nil || calls != 1 || len(c.Delays()) != 0 {
		t.Errorf("err %v calls %d delays %v", err, calls, c.Delays())
	}
}

func TestRunRestartsOnErrorWithGrowingBackoff(t *testing.T) {
	t.Parallel()
	c := newClock()
	cfg := quiet(c)
	calls := 0
	var hooks []int
	cfg.OnRestart = func(name string, restart int, err error, _ time.Duration) {
		if name != "svc" || !errors.Is(err, errBoom) {
			t.Errorf("hook got %q %v", name, err)
		}
		hooks = append(hooks, restart)
	}
	err := supervise.Run(t.Context(), "svc", func(context.Context) error {
		calls++
		if calls <= 5 {
			return errBoom
		}
		return nil
	}, cfg)
	if err != nil || calls != 6 {
		t.Fatalf("err %v calls %d", err, calls)
	}
	if want := seconds(1, 2, 4, 8, 8); !equal(c.Delays(), want) {
		t.Errorf("delays %v, want %v", c.Delays(), want)
	}
	if len(hooks) != 5 || hooks[0] != 1 || hooks[4] != 5 {
		t.Errorf("hooks %v", hooks)
	}
}

func TestRunRestartOnExit(t *testing.T) {
	t.Parallel()
	c := newClock()
	cfg := quiet(c)
	cfg.RestartOnExit = true
	ctx, cancel := context.WithCancel(t.Context())
	calls := 0
	err := supervise.Run(ctx, "svc", func(context.Context) error {
		calls++
		if calls == 4 {
			cancel()
		}
		return nil
	}, cfg)
	if err != nil || calls != 4 {
		t.Errorf("err %v calls %d", err, calls)
	}
}

func TestRunPanicFirewall(t *testing.T) {
	t.Parallel()
	c := newClock()
	cfg := quiet(c)
	var logs strings.Builder
	cfg.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	var gotErr error
	cfg.OnRestart = func(_ string, _ int, err error, _ time.Duration) { gotErr = err }
	calls := 0
	err := supervise.Run(t.Context(), "svc", func(context.Context) error {
		calls++
		if calls == 1 {
			panic("kaboom")
		}
		return nil
	}, cfg)
	if err != nil || calls != 2 {
		t.Fatalf("err %v calls %d", err, calls)
	}
	pe, ok := errors.AsType[*supervise.PanicError](gotErr)
	if !ok || pe.Value != "kaboom" || len(pe.Stack) == 0 {
		t.Fatalf("restart error %#v", gotErr)
	}
	if !strings.Contains(logs.String(), "kaboom") || !strings.Contains(logs.String(), "stack=") {
		t.Errorf("panic not logged with stack: %s", logs.String())
	}
	if !strings.Contains(pe.Error(), "kaboom") {
		t.Errorf("message = %q", pe.Error())
	}
}

func TestPanicErrorUnwrap(t *testing.T) {
	t.Parallel()
	c := newClock()
	cfg := quiet(c)
	cfg.MaxRestarts = 1
	err := supervise.Run(t.Context(), "svc", func(context.Context) error { panic(errBoom) }, cfg)
	if !errors.Is(err, errBoom) || !errors.Is(err, supervise.ErrRestartBudget) {
		t.Errorf("err = %v", err)
	}
	if (&supervise.PanicError{Value: "text"}).Unwrap() != nil {
		t.Error("non-error panic value must not unwrap")
	}
}

func TestRunBudgetExhausted(t *testing.T) {
	t.Parallel()
	c := newClock()
	cfg := quiet(c)
	cfg.MaxRestarts = 3
	calls := 0
	err := supervise.Run(t.Context(), "svc", func(context.Context) error { calls++; return errBoom }, cfg)
	if !errors.Is(err, supervise.ErrRestartBudget) || !errors.Is(err, errBoom) {
		t.Fatalf("err = %v", err)
	}
	if calls != 4 { // first run + 3 restarts
		t.Errorf("calls = %d, want 4", calls)
	}
	if !strings.Contains(err.Error(), "svc") || !strings.Contains(err.Error(), "in total") {
		t.Errorf("message = %q", err)
	}
}

func TestRunBudgetExhaustedAfterCleanExitHasNoCause(t *testing.T) {
	t.Parallel()
	c := newClock()
	cfg := quiet(c)
	cfg.MaxRestarts, cfg.RestartOnExit = 2, true
	err := supervise.Run(t.Context(), "svc", func(context.Context) error { return nil }, cfg)
	if !errors.Is(err, supervise.ErrRestartBudget) {
		t.Errorf("err = %v", err)
	}
}

func TestRunRestartWindowSlides(t *testing.T) {
	t.Parallel()
	c := newClock()
	cfg := quiet(c)
	cfg.Backoff = backoff.Constant{Delay: time.Second}
	cfg.MaxRestarts, cfg.RestartWindow = 2, 10*time.Second

	// Each run lasts 20s, so restarts are always more than one window apart:
	// the budget never runs out; succeed on the 8th call.
	calls := 0
	err := supervise.Run(t.Context(), "svc", func(context.Context) error {
		calls++
		c.Advance(20 * time.Second)
		if calls < 8 {
			return errBoom
		}
		return nil
	}, cfg)
	if err != nil || calls != 8 {
		t.Errorf("slow failures: err %v calls %d", err, calls)
	}

	// Fast failures inside the window exhaust it and the message names the window.
	calls = 0
	err = supervise.Run(t.Context(), "svc", func(context.Context) error { calls++; return errBoom }, cfg)
	if !errors.Is(err, supervise.ErrRestartBudget) || calls != 3 {
		t.Errorf("fast failures: err %v calls %d", err, calls)
	}
	if !strings.Contains(err.Error(), "within 10s") {
		t.Errorf("message = %q", err)
	}
}

func TestRunHealthyRunResetsBackoff(t *testing.T) {
	t.Parallel()
	c := newClock()
	cfg := quiet(c)
	cfg.HealthyAfter = time.Minute
	calls := 0
	err := supervise.Run(t.Context(), "svc", func(context.Context) error {
		calls++
		switch calls {
		case 1, 2, 3: // crash loop: 1s, 2s, 4s
			return errBoom
		case 4: // healthy for a while, then fails: backoff restarts at 1s
			c.Advance(2 * time.Minute)
			return errBoom
		case 5: // crashes at once again: 2s
			return errBoom
		}
		return nil
	}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if want := seconds(1, 2, 4, 1, 2); !equal(c.Delays(), want) {
		t.Errorf("delays %v, want %v", c.Delays(), want)
	}
}

func TestRunWithoutHealthyAfterNeverResets(t *testing.T) {
	t.Parallel()
	c := newClock()
	cfg := quiet(c)
	calls := 0
	_ = supervise.Run(t.Context(), "svc", func(context.Context) error {
		calls++
		c.Advance(time.Hour)
		if calls < 4 {
			return errBoom
		}
		return nil
	}, cfg)
	if want := seconds(1, 2, 4); !equal(c.Delays(), want) {
		t.Errorf("delays %v, want %v", c.Delays(), want)
	}
}

func TestRunContextCancelledWhileRunning(t *testing.T) {
	t.Parallel()
	c := newClock()
	ctx, cancel := context.WithCancel(t.Context())
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- supervise.Run(ctx, "svc", func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		}, quiet(c))
	}()
	<-started
	cancel()
	if err := <-done; err != nil {
		t.Errorf("err = %v, want nil on cancellation", err)
	}
}

func TestRunContextCancelledDuringBackoff(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cfg := supervise.Config{
		Backoff:   backoff.Constant{Delay: time.Hour},
		Logger:    slog.New(slog.DiscardHandler),
		OnRestart: func(string, int, error, time.Duration) { cancel() },
	}
	done := make(chan error, 1)
	go func() {
		done <- supervise.Run(ctx, "svc", func(context.Context) error { return errBoom }, cfg) // real timer
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("err = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("did not abort the backoff wait")
	}
}

func TestRunContextAlreadyCancelled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	called := false
	err := supervise.Run(ctx, "svc", func(context.Context) error { called = true; return nil }, supervise.Config{})
	if err != nil || called {
		t.Errorf("err %v called %v", err, called)
	}
}

func TestRunDefaultConfigUsesRealClockAndDefaultLogger(t *testing.T) {
	t.Parallel()
	calls := 0
	cfg := supervise.Config{Backoff: backoff.Constant{}, Logger: slog.New(slog.DiscardHandler)}
	err := supervise.Run(t.Context(), "svc", func(context.Context) error {
		calls++
		if calls < 3 {
			return errBoom
		}
		return nil
	}, cfg)
	if err != nil || calls != 3 {
		t.Errorf("err %v calls %d", err, calls)
	}
	// Nil logger falls back to slog.Default without panicking.
	if err := supervise.Run(
		t.Context(),
		"svc",
		func(context.Context) error { return nil },
		supervise.Config{},
	); err != nil {
		t.Error(err)
	}
}

func TestGroupFirstGiveUpCancelsOthers(t *testing.T) {
	t.Parallel()
	before := runtime.NumGoroutine()
	c := newClock()
	cfg := quiet(c)
	cfg.MaxRestarts = 1
	g, ctx := supervise.NewGroup(t.Context(), cfg)

	stopped, running := make(chan struct{}), make(chan struct{})
	g.Go("steady", func(ctx context.Context) error {
		close(running)
		<-ctx.Done()
		close(stopped)
		return nil
	})
	<-running
	g.Go("crashy", func(context.Context) error { return errBoom })

	err := g.Wait()
	if !errors.Is(err, supervise.ErrRestartBudget) || !errors.Is(err, errBoom) {
		t.Errorf("Wait = %v", err)
	}
	select {
	case <-stopped:
	default:
		t.Error("the steady function was not stopped")
	}
	if ctx.Err() == nil {
		t.Error("group context not cancelled after Wait")
	}
	if cause := context.Cause(ctx); !errors.Is(cause, supervise.ErrRestartBudget) {
		t.Errorf("cause = %v", cause)
	}
	assertNoLeak(t, before)
}

func TestGroupCleanExitsAndWith(t *testing.T) {
	t.Parallel()
	before := runtime.NumGoroutine()
	c := newClock()
	g, _ := supervise.NewGroup(t.Context(), quiet(c))
	var mu sync.Mutex
	ran := map[string]int{}
	record := func(n string) { mu.Lock(); ran[n]++; mu.Unlock() }
	g.Go("a", func(context.Context) error { record("a"); return nil })
	cfg := quiet(c)
	cfg.MaxRestarts = 5
	calls := 0
	g.GoWith("b", cfg, func(context.Context) error {
		record("b")
		calls++
		if calls < 3 {
			return errBoom
		}
		return nil
	})
	if err := g.Wait(); err != nil {
		t.Errorf("Wait = %v", err)
	}
	if ran["a"] != 1 || ran["b"] != 3 {
		t.Errorf("ran = %v", ran)
	}
	assertNoLeak(t, before)
}

func TestGroupParentCancellation(t *testing.T) {
	t.Parallel()
	before := runtime.NumGoroutine()
	parent, cancel := context.WithCancel(t.Context())
	g, _ := supervise.NewGroup(parent, quiet(newClock()))
	for _, n := range []string{"a", "b", "c"} {
		g.Go(n, func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	}
	cancel()
	if err := g.Wait(); err != nil {
		t.Errorf("Wait = %v", err)
	}
	assertNoLeak(t, before)
}

// assertNoLeak waits briefly for goroutines started by the test to exit.
func assertNoLeak(t *testing.T, before int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before+8 { // slack for parallel sibling tests
		if time.Now().After(deadline) {
			t.Fatalf("goroutines: %d before, %d after", before, runtime.NumGoroutine())
		}
		time.Sleep(10 * time.Millisecond)
	}
}
