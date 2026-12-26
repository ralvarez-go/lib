package outbox_test

import (
	"math"
	"testing"
	"time"

	"go.ralva.dev/lib/outbox"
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

func TestDelayIsTheUnjitteredBackoff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		attempts int
		want     time.Duration
	}{{0, time.Second}, {1, time.Second}, {2, 2 * time.Second}, {5, 16 * time.Second}, {6, 32 * time.Second}, {7, time.Minute}, {1 << 20, time.Minute}}
	for _, tt := range tests {
		if got := outbox.Delay(tt.attempts, time.Second, time.Minute); got != tt.want {
			t.Fatalf("Delay(%d) = %v, want %v", tt.attempts, got, tt.want)
		}
	}
}

func TestDelaySaturatesWithoutOverflow(t *testing.T) {
	t.Parallel()

	limit := time.Duration(math.MaxInt64)
	if got := outbox.Delay(100, time.Second, limit); got != limit {
		t.Fatalf("Delay(100, 1s, MaxInt64) = %v, want %v", got, limit)
	}
	if got := outbox.Delay(100, 0, time.Minute); got != 0 {
		t.Fatalf("Delay(100, 0, 1m) = %v, want 0", got)
	}
}

func TestJitterKeepsTheLowerHalf(t *testing.T) {
	t.Parallel()

	const delay = 8 * time.Second
	if got := outbox.Jitter(delay, func() float64 { return 0 }); got != delay/2 {
		t.Fatalf("Jitter at rand=0 = %v, want %v", got, delay/2)
	}
	if got := outbox.Jitter(delay, func() float64 { return 1 }); got != delay {
		t.Fatalf("Jitter at rand=1 = %v, want %v", got, delay)
	}
	if got := outbox.Jitter(0, func() float64 { return 0.5 }); got != 0 {
		t.Fatalf("Jitter of zero = %v", got)
	}
}
