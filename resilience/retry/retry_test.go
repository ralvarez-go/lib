package retry_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ralvarezdev/resilience/backoff"
	"github.com/ralvarezdev/resilience/retry"
)

var errBoom = errors.New("boom")

// fakeSleep records delays and never actually waits.
type fakeSleep struct{ delays []time.Duration }

func (f *fakeSleep) sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("fake sleep: %w", err)
	}
	f.delays = append(f.delays, d)
	return nil
}

func policy(f *fakeSleep) retry.Policy {
	return retry.Policy{Backoff: backoff.Constant{Delay: time.Second}, Sleep: f.sleep}
}

func TestDoSucceedsFirstTry(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	got, err := retry.Do(t.Context(), policy(f), func(_ context.Context, attempt int) (string, error) {
		return fmt.Sprint("ok", attempt), nil
	})
	if err != nil || got != "ok1" {
		t.Fatalf("got %q, %v", got, err)
	}
	if len(f.delays) != 0 {
		t.Errorf("slept %v", f.delays)
	}
}

func TestDoRetriesThenSucceeds(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	var seen []int
	got, err := retry.Do(t.Context(), policy(f), func(_ context.Context, attempt int) (int, error) {
		seen = append(seen, attempt)
		if attempt < 3 {
			return 0, errBoom
		}
		return 42, nil
	})
	if err != nil || got != 42 {
		t.Fatalf("got %d, %v", got, err)
	}
	if fmt.Sprint(seen) != "[1 2 3]" || len(f.delays) != 2 {
		t.Errorf("attempts %v delays %v", seen, f.delays)
	}
}

func TestDoExhaustsDefaultAttempts(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	calls := 0
	_, err := retry.Do(t.Context(), policy(f), func(context.Context, int) (int, error) {
		calls++
		return 0, errBoom
	})
	if calls != retry.DefaultMaxAttempts {
		t.Errorf("calls = %d, want %d", calls, retry.DefaultMaxAttempts)
	}
	re, ok := errors.AsType[*retry.Error](err)
	if !ok || re.Attempts != calls {
		t.Fatalf("error %v, want *retry.Error with %d attempts", err, calls)
	}
	if !errors.Is(err, errBoom) {
		t.Errorf("last error not reachable: %v", err)
	}
	if len(f.delays) != calls-1 {
		t.Errorf("delays %v: no wait expected after the final attempt", f.delays)
	}
}

func TestDoMaxAttemptsExplicit(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	p := policy(f)
	p.MaxAttempts = 5
	calls := 0
	err := retry.DoErr(t.Context(), p, func(context.Context, int) error { calls++; return errBoom })
	if calls != 5 {
		t.Errorf("calls = %d", calls)
	}
	if re, _ := errors.AsType[*retry.Error](err); re == nil || re.Attempts != 5 {
		t.Errorf("error = %v", err)
	}
}

func TestDoUnlimitedUntilSuccess(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	p := policy(f)
	p.MaxAttempts = -1
	err := retry.DoErr(t.Context(), p, func(_ context.Context, attempt int) error {
		if attempt < 50 {
			return errBoom
		}
		return nil
	})
	if err != nil || len(f.delays) != 49 {
		t.Errorf("err %v delays %d", err, len(f.delays))
	}
}

func TestDoUnlimitedStopsOnContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	f := &fakeSleep{}
	p := policy(f)
	p.MaxAttempts = -1
	err := retry.DoErr(ctx, p, func(_ context.Context, attempt int) error {
		if attempt == 4 {
			cancel()
		}
		return errBoom
	})
	if !errors.Is(err, context.Canceled) || !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want both Canceled and boom", err)
	}
	if re, _ := errors.AsType[*retry.Error](err); re == nil || re.Attempts != 4 {
		t.Errorf("error = %#v", err)
	}
}

func TestDoContextAlreadyDone(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	called := false
	err := retry.DoErr(ctx, retry.Policy{}, func(context.Context, int) error { called = true; return nil })
	if called || !errors.Is(err, context.Canceled) {
		t.Errorf("called %v err %v", called, err)
	}
}

func TestDoContextCancelledDuringBackoff(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	p := retry.Policy{
		Backoff:     backoff.Constant{Delay: time.Hour},
		MaxAttempts: 5,
		OnRetry:     func(int, error, time.Duration) { cancel() }, // cancels while the real sleep is about to start
	}
	start := time.Now()
	err := retry.DoErr(ctx, p, func(context.Context, int) error { return errBoom })
	if time.Since(start) > 5*time.Second {
		t.Fatal("did not abort the wait")
	}
	if !errors.Is(err, context.Canceled) || !errors.Is(err, errBoom) {
		t.Errorf("err = %v", err)
	}
}

func TestDoRealSleepZeroDelay(t *testing.T) {
	t.Parallel()
	p := retry.Policy{Backoff: backoff.Constant{}, MaxAttempts: 3}
	calls := 0
	err := retry.DoErr(t.Context(), p, func(context.Context, int) error { calls++; return errBoom })
	if calls != 3 || err == nil {
		t.Errorf("calls %d err %v", calls, err)
	}
}

func TestRetryableFilter(t *testing.T) {
	t.Parallel()
	errTemp := errors.New("temporary")
	f := &fakeSleep{}
	p := policy(f)
	p.Retryable = func(err error) bool { return errors.Is(err, errTemp) }
	calls := 0
	err := retry.DoErr(t.Context(), p, func(context.Context, int) error {
		calls++
		if calls == 1 {
			return errTemp
		}
		return errBoom
	})
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
	if !errors.Is(err, errBoom) {
		t.Errorf("err = %v", err)
	}
}

func TestDefaultClassifierSkipsCanceledButRetriesDeadline(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	calls := 0
	err := retry.DoErr(t.Context(), policy(f), func(context.Context, int) error {
		calls++
		return fmt.Errorf("wrapped: %w", context.Canceled)
	})
	if calls != 1 || !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: calls %d err %v", calls, err)
	}

	calls = 0
	_ = retry.DoErr(t.Context(), policy(f), func(context.Context, int) error {
		calls++
		return context.DeadlineExceeded
	})
	if calls != retry.DefaultMaxAttempts {
		t.Errorf("deadline: calls %d, want retried", calls)
	}
}

func TestPermanent(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	p := policy(f)
	p.Retryable = func(error) bool { return true }
	calls := 0
	err := retry.DoErr(t.Context(), p, func(context.Context, int) error {
		calls++
		return retry.Permanent(errBoom)
	})
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
	if !errors.Is(err, errBoom) || err == nil {
		t.Errorf("err = %v", err)
	}
	if re, _ := errors.AsType[*retry.Error](err); re == nil || re.Attempts != 1 {
		t.Errorf("error = %#v", err)
	}
	if retry.Permanent(nil) != nil || retry.After(nil, time.Second) != nil {
		t.Error("nil must stay nil")
	}
	if got := retry.Permanent(errBoom).Error(); got != "boom" {
		t.Errorf("message = %q", got)
	}
}

func TestAfterHint(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	p := policy(f) // backoff 1s
	p.MaxAttempts = 4
	var hooked []time.Duration
	p.OnRetry = func(_ int, _ error, d time.Duration) { hooked = append(hooked, d) }
	err := retry.DoErr(t.Context(), p, func(_ context.Context, attempt int) error {
		switch attempt {
		case 1:
			return retry.After(errBoom, 30*time.Second) // larger: honored
		case 2:
			return retry.After(errBoom, time.Millisecond) // smaller: backoff wins
		case 3:
			return retry.After(errBoom, -time.Second) // ignored
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{30 * time.Second, time.Second, time.Second}
	if fmt.Sprint(f.delays) != fmt.Sprint(want) || fmt.Sprint(hooked) != fmt.Sprint(want) {
		t.Errorf("delays %v hooked %v, want %v", f.delays, hooked, want)
	}
	if got := retry.After(errBoom, time.Second).Error(); got != "boom" {
		t.Errorf("message = %q", got)
	}
	if !errors.Is(retry.After(errBoom, time.Second), errBoom) {
		t.Error("After must unwrap")
	}
}

func TestOnRetryArguments(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	p := policy(f)
	var got []string
	p.OnRetry = func(attempt int, err error, d time.Duration) {
		got = append(got, fmt.Sprint(attempt, err, d))
	}
	_ = retry.DoErr(t.Context(), p, func(context.Context, int) error { return errBoom })
	if fmt.Sprint(got) != "[1boom 1s 2boom 1s]" && fmt.Sprint(got) != "[1 boom 1s 2 boom 1s]" {
		t.Errorf("got %v", got)
	}
	if len(got) != 2 {
		t.Errorf("OnRetry fired %d times, want 2", len(got))
	}
}

func TestBackoffStrategyReceivesAttempt(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	p := retry.Policy{
		Backoff:     backoff.Exponential{Initial: time.Second, Factor: 2},
		MaxAttempts: 4,
		Sleep:       f.sleep,
	}
	_ = retry.DoErr(t.Context(), p, func(context.Context, int) error { return errBoom })
	if fmt.Sprint(f.delays) != fmt.Sprint([]time.Duration{time.Second, 2 * time.Second, 4 * time.Second}) {
		t.Errorf("delays %v", f.delays)
	}
}

func TestPerAttemptTimeout(t *testing.T) {
	t.Parallel()
	f := &fakeSleep{}
	p := policy(f)
	p.PerAttemptTimeout = 20 * time.Millisecond
	calls := 0
	got, err := retry.Do(t.Context(), p, func(ctx context.Context, attempt int) (int, error) {
		calls++
		if attempt < 3 {
			<-ctx.Done()
			return 0, ctx.Err()
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Error("attempt context has no deadline")
		}
		return 7, nil
	})
	if err != nil || got != 7 || calls != 3 {
		t.Errorf("got %d err %v calls %d", got, err, calls)
	}
}

func TestErrorMessage(t *testing.T) {
	t.Parallel()
	e := &retry.Error{Attempts: 3, Err: errBoom}
	if got := e.Error(); got != "retry: gave up after 3 attempt(s): boom" {
		t.Errorf("message = %q", got)
	}
	if !errors.Is(e, errBoom) {
		t.Error("Unwrap broken")
	}
}
