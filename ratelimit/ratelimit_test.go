package ratelimit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ralvarezdev/ratelimit"
)

var errDown = errors.New("store unreachable")

// stubLimiter answers Allow with a fixed result and error, and records Refund.
type stubLimiter struct {
	err      error
	refunded []string
	result   ratelimit.Result
}

func (s *stubLimiter) Allow(context.Context, string) (ratelimit.Result, error) {
	return s.result, s.err
}

func (s *stubLimiter) Refund(_ context.Context, key string) error {
	s.refunded = append(s.refunded, key)

	return nil
}

func (*stubLimiter) Policy() ratelimit.Policy {
	return ratelimit.Policy{Quota: 3, Window: time.Hour}
}

// plainLimiter has no Refund and no Policy.
type plainLimiter struct{}

func (plainLimiter) Allow(context.Context, string) (ratelimit.Result, error) {
	return ratelimit.Result{Allowed: false, RetryAfter: time.Second}, nil
}

func TestFailOpen_PassesDecisionsThrough(t *testing.T) {
	t.Parallel()
	want := ratelimit.Result{Allowed: false, RetryAfter: 5 * time.Second, Limit: 3}
	l := ratelimit.FailOpen(&stubLimiter{result: want}, nil)

	got, err := l.Allow(context.Background(), "k")
	if err != nil || got != want {
		t.Fatalf("Allow = %+v, %v; want the limiter's own denial %+v", got, err, want)
	}
}

func TestFailOpen_AllowsAndReportsALimiterError(t *testing.T) {
	t.Parallel()
	var gotKey string
	var gotErr error
	l := ratelimit.FailOpen(&stubLimiter{err: errDown, result: ratelimit.Result{Limit: 3}},
		func(_ context.Context, key string, err error) { gotKey, gotErr = key, err })

	got, err := l.Allow(context.Background(), "mail:a@b.c")
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if want := (ratelimit.Result{Allowed: true, Degraded: true}); got != want {
		t.Errorf("result = %+v, want %+v", got, want)
	}
	if gotKey != "mail:a@b.c" || !errors.Is(gotErr, errDown) {
		t.Errorf("onError got key %q err %v", gotKey, gotErr)
	}

	// A nil onError is fine.
	if got, err = ratelimit.FailOpen(&stubLimiter{err: errDown}, nil).
		Allow(context.Background(), "k"); err != nil ||
		!got.Allowed {
		t.Errorf("nil onError: %+v, %v", got, err)
	}
}

func TestFailOpen_KeepsRefundAndPolicy(t *testing.T) {
	t.Parallel()
	inner := &stubLimiter{}
	l := ratelimit.FailOpen(inner, nil)

	var _ ratelimit.Refunder = l
	if err := l.Refund(context.Background(), "k"); err != nil || len(inner.refunded) != 1 || inner.refunded[0] != "k" {
		t.Errorf("Refund did not reach the wrapped limiter: %v, %v", err, inner.refunded)
	}
	if got := l.Policy(); got != (ratelimit.Policy{Quota: 3, Window: time.Hour}) {
		t.Errorf("Policy = %+v", got)
	}

	// Over a limiter with neither capability both are harmless.
	plain := ratelimit.FailOpen(plainLimiter{}, nil)
	if err := plain.Refund(context.Background(), "k"); err != nil {
		t.Errorf("Refund over a plain limiter = %v, want a no-op", err)
	}
	if got := plain.Policy(); got != (ratelimit.Policy{}) {
		t.Errorf("Policy over a plain limiter = %+v, want zero", got)
	}
}

func TestPerWindow(t *testing.T) {
	t.Parallel()
	cfg := ratelimit.PerWindow(3, time.Hour)
	if cfg.Burst != 3 || cfg.Rate != 3.0/3600 {
		t.Fatalf("cfg = %+v", cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if p := cfg.Policy(); p.Quota != 3 || p.Window != time.Hour {
		t.Errorf("Policy = %+v, want 3 per hour back", p)
	}
	for name, bad := range map[string]ratelimit.Config{
		"zero n":      ratelimit.PerWindow(0, time.Hour),
		"zero window": ratelimit.PerWindow(3, 0),
		"negative":    ratelimit.PerWindow(-1, -time.Second),
	} {
		if bad.Validate() == nil {
			t.Errorf("%s: Validate accepted %+v", name, bad)
		}
	}
}

func TestFailClosed_ReportsTheOutageAsASentinel(t *testing.T) {
	t.Parallel()
	var gotKey string
	var gotErr error
	l := ratelimit.FailClosed(&stubLimiter{err: errDown},
		func(_ context.Context, key string, err error) { gotKey, gotErr = key, err })

	got, err := l.Allow(context.Background(), "login:a")
	if !errors.Is(err, ratelimit.ErrLimiterUnavailable) || !errors.Is(err, errDown) {
		t.Fatalf("err = %v, want ErrLimiterUnavailable wrapping the cause", err)
	}
	if got != (ratelimit.Result{}) {
		t.Errorf("result = %+v, want zero", got)
	}
	if gotKey != "login:a" || !errors.Is(gotErr, errDown) {
		t.Errorf("onError got key %q err %v", gotKey, gotErr)
	}

	// Decisions pass through, and a nil onError is fine.
	want := ratelimit.Result{Allowed: false, RetryAfter: time.Second, Limit: 3}
	if got, err = ratelimit.FailClosed(&stubLimiter{result: want}, nil).
		Allow(context.Background(), "k"); err != nil ||
		got != want {
		t.Errorf("pass-through = %+v, %v", got, err)
	}
	if _, err = ratelimit.FailClosed(&stubLimiter{err: errDown}, nil).
		Allow(context.Background(), "k"); !errors.Is(
		err,
		ratelimit.ErrLimiterUnavailable,
	) {
		t.Errorf("nil onError: %v", err)
	}
}

func TestFailClosed_KeepsRefundAndPolicy(t *testing.T) {
	t.Parallel()
	inner := &stubLimiter{}
	l := ratelimit.FailClosed(inner, nil)

	if err := l.Refund(context.Background(), "k"); err != nil || len(inner.refunded) != 1 {
		t.Errorf("Refund = %v, %v", err, inner.refunded)
	}
	if got := l.Policy(); got != (ratelimit.Policy{Quota: 3, Window: time.Hour}) {
		t.Errorf("Policy = %+v", got)
	}
}
