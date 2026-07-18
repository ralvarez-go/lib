// Package memory implements ratelimit.Limiter with an in-process token
// bucket per key. Suitable for tests and single-instance deployments where
// no shared store is configured — the same role internal/noop plays for
// finance-platform's other ports. State is lost on restart and not shared
// across processes; use valkey for a multi-instance deployment.
package memory

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ralvarezdev/ratelimit"
)

// bucket is one key's token-bucket state.
type bucket struct {
	updatedAt time.Time
	tokens    float64
}

// Limiter implements ratelimit.Limiter with an in-memory token bucket per
// key, guarded by a single mutex. Fine for the request volumes memory is
// meant for (tests, single-instance fallback); a sharded lock isn't worth
// the complexity here.
type Limiter struct {
	buckets map[string]*bucket
	mu      sync.Mutex
	rate    float64
	burst   int
}

// New constructs a Limiter from cfg. Returns an error if cfg fails
// Validate.
func New(cfg ratelimit.Config) (*Limiter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("memory: %w", err)
	}
	return &Limiter{
		rate:    cfg.Rate,
		burst:   cfg.Burst,
		buckets: make(map[string]*bucket),
	}, nil
}

// Allow implements ratelimit.Limiter.
func (l *Limiter) Allow(_ context.Context, key string) (ratelimit.Result, error) {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: float64(l.burst), updatedAt: now}
		l.buckets[key] = b
	}

	elapsed := now.Sub(b.updatedAt).Seconds()
	b.tokens = min(float64(l.burst), b.tokens+elapsed*l.rate)
	b.updatedAt = now

	if b.tokens < 1 {
		retryAfter := time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
		return ratelimit.Result{Allowed: false, Remaining: 0, RetryAfter: retryAfter}, nil
	}

	b.tokens--
	return ratelimit.Result{Allowed: true, Remaining: int(b.tokens)}, nil
}
