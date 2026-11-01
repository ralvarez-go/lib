package outbox_test

import (
	"testing"
	"time"

	"go.ralvarez.dev/outbox"
)

func TestBackoffDoublesFromBaseAndCaps(t *testing.T) {
	t.Parallel()

	const (
		base    = time.Second
		ceiling = time.Minute
	)
	// rand = 1 returns the full delay: equal jitter is delay/2 + rand*delay/2.
	full := func() float64 { return 1 }

	tests := []struct {
		name     string
		attempts int
		want     time.Duration
	}{
		{"first failure waits the base", 1, time.Second},
		{"second doubles", 2, 2 * time.Second},
		{"third doubles again", 3, 4 * time.Second},
		{"capped at ceiling", 10, ceiling},
		{"huge attempt count does not overflow", 1 << 20, ceiling},
		{"zero is treated as the first", 0, time.Second},
		{"negative is treated as the first", -3, time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := outbox.Backoff(tt.attempts, base, ceiling, full); got != tt.want {
				t.Fatalf("Backoff(%d) = %v, want %v", tt.attempts, got, tt.want)
			}
		})
	}
}

func TestBackoffEqualJitterStaysInUpperHalf(t *testing.T) {
	t.Parallel()

	low := outbox.Backoff(3, time.Second, time.Minute, func() float64 { return 0 })
	if low != 2*time.Second {
		t.Fatalf("rand=0 gave %v, want half of 4s", low)
	}

	mid := outbox.Backoff(3, time.Second, time.Minute, func() float64 { return 0.5 })
	if mid != 3*time.Second {
		t.Fatalf("rand=0.5 gave %v, want 3s", mid)
	}
}

func TestBackoffClampsAMisbehavingRand(t *testing.T) {
	t.Parallel()

	const ceiling = 8 * time.Second
	if got := outbox.Backoff(4, time.Second, ceiling, func() float64 { return 7 }); got != ceiling {
		t.Fatalf("rand=7 gave %v, want the ceiling %v", got, ceiling)
	}
	if got := outbox.Backoff(4, time.Second, ceiling, func() float64 { return -7 }); got != ceiling/2 {
		t.Fatalf("rand=-7 gave %v, want half the delay", got)
	}
}
