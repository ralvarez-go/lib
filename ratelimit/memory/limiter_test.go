package memory

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ralvarezdev/ratelimit"
)

func TestLimiter_AllowWithinBurst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := New(ratelimit.Config{Rate: 1, Burst: 3})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}

	for i := range 3 {
		result, allowErr := limiter.Allow(ctx, "key")
		if allowErr != nil {
			t.Fatalf("allow %d: %v", i, allowErr)
		}
		if !result.Allowed {
			t.Fatalf("allow %d: expected allowed, got denied", i)
		}
	}
}

func TestLimiter_DeniesOverBurst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := New(ratelimit.Config{Rate: 1, Burst: 2})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}

	for range 2 {
		if _, allowErr := limiter.Allow(ctx, "key"); allowErr != nil {
			t.Fatalf("allow: %v", allowErr)
		}
	}

	result, err := limiter.Allow(ctx, "key")
	if err != nil {
		t.Fatalf("allow: %v", err)
	}
	if result.Allowed {
		t.Fatal("expected denied over burst, got allowed")
	}
	if result.RetryAfter <= 0 {
		t.Fatalf("expected positive retry-after, got %v", result.RetryAfter)
	}
}

func TestLimiter_RefillsOverTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		limiter, err := New(ratelimit.Config{Rate: 10, Burst: 1})
		if err != nil {
			t.Fatalf("failed to construct limiter: %v", err)
		}

		if _, allowErr := limiter.Allow(ctx, "key"); allowErr != nil {
			t.Fatalf("allow: %v", allowErr)
		}
		if result, allowErr := limiter.Allow(ctx, "key"); allowErr != nil {
			t.Fatalf("allow: %v", allowErr)
		} else if result.Allowed {
			t.Fatal("expected denied immediately after spending the only token")
		}

		// The limiter reads the clock through time.Now, which synctest fakes:
		// the sleep advances the window without waiting on the wall clock.
		time.Sleep(150 * time.Millisecond)

		result, err := limiter.Allow(ctx, "key")
		if err != nil {
			t.Fatalf("allow: %v", err)
		}
		if !result.Allowed {
			t.Fatal("expected allowed after refill window elapsed")
		}
	})
}

func TestLimiter_KeysAreIndependent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := New(ratelimit.Config{Rate: 1, Burst: 1})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}

	if _, allowErr := limiter.Allow(ctx, "a"); allowErr != nil {
		t.Fatalf("allow a: %v", allowErr)
	}
	result, err := limiter.Allow(ctx, "b")
	if err != nil {
		t.Fatalf("allow b: %v", err)
	}
	if !result.Allowed {
		t.Fatal("expected key b to have its own bucket")
	}
}

func TestNew_RejectsInvalidConfig(t *testing.T) {
	t.Parallel()
	if _, err := New(ratelimit.Config{Rate: 0, Burst: 1}); err == nil {
		t.Fatal("expected error for zero rate")
	}
	if _, err := New(ratelimit.Config{Rate: 1, Burst: 0}); err == nil {
		t.Fatal("expected error for zero burst")
	}
}

func TestLimiter_EvictsIdleKeys(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := New(ratelimit.Config{Rate: 1, Burst: 2}) // idle TTL 2s
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	clock := time.Now()
	limiter.now = func() time.Time { return clock }

	for _, k := range []string{"a", "b", "c"} {
		if _, allowErr := limiter.Allow(ctx, k); allowErr != nil {
			t.Fatalf("allow: %v", allowErr)
		}
	}
	if got := len(limiter.buckets); got != 3 {
		t.Fatalf("expected 3 buckets, got %d", got)
	}

	clock = clock.Add(3 * time.Second)
	if _, allowErr := limiter.Allow(ctx, "d"); allowErr != nil {
		t.Fatalf("allow: %v", allowErr)
	}
	if got := len(limiter.buckets); got != 1 {
		t.Fatalf("expected idle keys evicted leaving 1 bucket, got %d", got)
	}
}

func TestLimiter_EvictionKeepsActiveKeyState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := New(ratelimit.Config{Rate: 1, Burst: 2})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	clock := time.Now()
	limiter.now = func() time.Time { return clock }

	for range 2 {
		limiter.Allow(ctx, "hot")
	}
	clock = clock.Add(1500 * time.Millisecond) // < idle TTL; sweep must keep it
	limiter.Allow(ctx, "hot")
	limiter.Allow(ctx, "other")
	clock = clock.Add(600 * time.Millisecond) // sweep due; "hot" idle 600ms
	result, _ := limiter.Allow(ctx, "hot")
	if !result.Allowed {
		t.Fatalf("expected hot key allowed after partial refill")
	}
	if result2, _ := limiter.Allow(ctx, "hot"); result2.Allowed {
		t.Fatalf("hot key state was lost: second call should be denied")
	}
}

func TestLimiter_LimitResetPolicy(t *testing.T) {
	t.Parallel()
	l, err := New(ratelimit.Config{Rate: 2, Burst: 4})
	if err != nil {
		t.Fatal(err)
	}
	if p := l.Policy(); p.Quota != 4 || p.Window != 2*time.Second {
		t.Fatalf("policy = %+v", p)
	}
	res, _ := l.Allow(context.Background(), "k")
	if res.Limit != 4 || res.Reset < 400*time.Millisecond || res.Reset > 600*time.Millisecond {
		t.Fatalf("limit/reset = %d/%v", res.Limit, res.Reset)
	}
}

func TestLimiter_RefundReturnsASpentToken(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := New(ratelimit.Config{Rate: 0.001, Burst: 2})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	for range 2 {
		if _, allowErr := limiter.Allow(ctx, "key"); allowErr != nil {
			t.Fatalf("allow: %v", allowErr)
		}
	}
	if result, _ := limiter.Allow(ctx, "key"); result.Allowed {
		t.Fatal("bucket should be empty before the refund")
	}

	if refundErr := limiter.Refund(ctx, "key"); refundErr != nil {
		t.Fatalf("refund: %v", refundErr)
	}

	result, err := limiter.Allow(ctx, "key")
	if err != nil {
		t.Fatalf("allow: %v", err)
	}
	if !result.Allowed {
		t.Fatal("expected the refunded token to be spendable")
	}
	if again, _ := limiter.Allow(ctx, "key"); again.Allowed {
		t.Fatal("a refund returns one token, not two")
	}
}

func TestLimiter_RefundNeverExceedsBurst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := New(ratelimit.Config{Rate: 0.001, Burst: 2})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	if _, allowErr := limiter.Allow(ctx, "key"); allowErr != nil {
		t.Fatalf("allow: %v", allowErr)
	}
	for range 5 {
		if refundErr := limiter.Refund(ctx, "key"); refundErr != nil {
			t.Fatalf("refund: %v", refundErr)
		}
	}

	allowed := 0
	for range 5 {
		if result, _ := limiter.Allow(ctx, "key"); result.Allowed {
			allowed++
		}
	}
	if allowed != 2 {
		t.Fatalf("allowed %d after over-refunding, want the burst of 2", allowed)
	}
}

func TestLimiter_RefundOfAnUnknownKeyIsANoOp(t *testing.T) {
	t.Parallel()
	limiter, err := New(ratelimit.Config{Rate: 1, Burst: 1})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	if refundErr := limiter.Refund(context.Background(), "never-seen"); refundErr != nil {
		t.Fatalf("refund: %v", refundErr)
	}
}

func TestLimiter_IsARefunder(t *testing.T) {
	t.Parallel()
	var _ ratelimit.Refunder = (*Limiter)(nil)
}
