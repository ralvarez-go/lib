package valkey_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"go.ralva.dev/lib/ratelimit"
	ratevalkey "go.ralva.dev/lib/ratelimit/valkey"
)

func TestLimiter_AllowWithinBurst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := ratevalkey.New(testClient, ratelimit.Config{Rate: 1, Burst: 3})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	key := uuid.New().String()

	for i := range 3 {
		result, allowErr := limiter.Allow(ctx, key)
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
	limiter, err := ratevalkey.New(testClient, ratelimit.Config{Rate: 1, Burst: 2})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	key := uuid.New().String()

	for range 2 {
		if _, allowErr := limiter.Allow(ctx, key); allowErr != nil {
			t.Fatalf("allow: %v", allowErr)
		}
	}

	result, err := limiter.Allow(ctx, key)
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
	ctx := context.Background()
	limiter, err := ratevalkey.New(testClient, ratelimit.Config{Rate: 10, Burst: 1})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	key := uuid.New().String()

	if _, allowErr := limiter.Allow(ctx, key); allowErr != nil {
		t.Fatalf("allow: %v", allowErr)
	}
	if result, allowErr := limiter.Allow(ctx, key); allowErr != nil {
		t.Fatalf("allow: %v", allowErr)
	} else if result.Allowed {
		t.Fatal("expected denied immediately after spending the only token")
	}

	time.Sleep(150 * time.Millisecond)

	result, err := limiter.Allow(ctx, key)
	if err != nil {
		t.Fatalf("allow: %v", err)
	}
	if !result.Allowed {
		t.Fatal("expected allowed after refill window elapsed")
	}
}

func TestLimiter_KeysAreIndependent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := ratevalkey.New(testClient, ratelimit.Config{Rate: 1, Burst: 1})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}

	if _, allowErr := limiter.Allow(ctx, uuid.New().String()); allowErr != nil {
		t.Fatalf("allow a: %v", allowErr)
	}
	result, err := limiter.Allow(ctx, uuid.New().String())
	if err != nil {
		t.Fatalf("allow b: %v", err)
	}
	if !result.Allowed {
		t.Fatal("expected independent key to have its own bucket")
	}
}

func TestLimiter_LimitResetPolicy(t *testing.T) {
	t.Parallel()
	limiter, err := ratevalkey.New(testClient, ratelimit.Config{Rate: 1, Burst: 4})
	if err != nil {
		t.Fatalf("construct: %v", err)
	}
	if p := limiter.Policy(); p.Quota != 4 || p.Window != 4*time.Second {
		t.Fatalf("policy = %+v", p)
	}
	result, err := limiter.Allow(context.Background(), uuid.New().String())
	if err != nil {
		t.Fatalf("allow: %v", err)
	}
	if result.Limit != 4 || result.Reset <= 0 || result.Reset > 4*time.Second {
		t.Fatalf("limit/reset = %d/%v", result.Limit, result.Reset)
	}
}

func TestLimiter_RefundReturnsASpentToken(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := ratevalkey.New(testClient, ratelimit.Config{Rate: 0.001, Burst: 2})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	key := uuid.New().String()
	for range 2 {
		if _, allowErr := limiter.Allow(ctx, key); allowErr != nil {
			t.Fatalf("allow: %v", allowErr)
		}
	}
	if result, _ := limiter.Allow(ctx, key); result.Allowed {
		t.Fatal("bucket should be empty before the refund")
	}

	if refundErr := limiter.Refund(ctx, key); refundErr != nil {
		t.Fatalf("refund: %v", refundErr)
	}

	result, err := limiter.Allow(ctx, key)
	if err != nil {
		t.Fatalf("allow: %v", err)
	}
	if !result.Allowed {
		t.Fatal("expected the refunded token to be spendable")
	}
	if again, _ := limiter.Allow(ctx, key); again.Allowed {
		t.Fatal("a refund returns one token, not two")
	}
}

func TestLimiter_RefundNeverExceedsBurst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := ratevalkey.New(testClient, ratelimit.Config{Rate: 0.001, Burst: 2})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	key := uuid.New().String()
	if _, allowErr := limiter.Allow(ctx, key); allowErr != nil {
		t.Fatalf("allow: %v", allowErr)
	}
	for range 5 {
		if refundErr := limiter.Refund(ctx, key); refundErr != nil {
			t.Fatalf("refund: %v", refundErr)
		}
	}

	allowed := 0
	for range 5 {
		if result, _ := limiter.Allow(ctx, key); result.Allowed {
			allowed++
		}
	}
	if allowed != 2 {
		t.Fatalf("allowed %d after over-refunding, want the burst of 2", allowed)
	}
}

func TestLimiter_RefundOfAnUnknownKeyIsANoOp(t *testing.T) {
	t.Parallel()
	limiter, err := ratevalkey.New(testClient, ratelimit.Config{Rate: 1, Burst: 1})
	if err != nil {
		t.Fatalf("failed to construct limiter: %v", err)
	}
	if refundErr := limiter.Refund(context.Background(), uuid.New().String()); refundErr != nil {
		t.Fatalf("refund: %v", refundErr)
	}
}

func TestLimiter_IsARefunder(t *testing.T) {
	t.Parallel()
	var _ ratelimit.Refunder = (*ratevalkey.Limiter)(nil)
	var _ ratelimit.Refunder = (*ratevalkey.GCRALimiter)(nil)
}
