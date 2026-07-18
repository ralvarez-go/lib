package valkey

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ralvarezdev/ratelimit"
)

func TestGCRALimiter_AllowWithinBurst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := NewGCRA(testClient, ratelimit.Config{Rate: 1, Burst: 3})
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

func TestGCRALimiter_DeniesOverBurst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := NewGCRA(testClient, ratelimit.Config{Rate: 1, Burst: 2})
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

func TestGCRALimiter_RefillsOverTime(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := NewGCRA(testClient, ratelimit.Config{Rate: 10, Burst: 1})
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
		t.Fatal("expected denied immediately after spending the only slot")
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

func TestGCRALimiter_KeysAreIndependent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limiter, err := NewGCRA(testClient, ratelimit.Config{Rate: 1, Burst: 1})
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
