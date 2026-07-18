package memory

import (
	"context"
	"testing"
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

	time.Sleep(150 * time.Millisecond)

	result, err := limiter.Allow(ctx, "key")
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
