// Package memory implements ratelimit.Limiter with an in-process token
// bucket per key. Suitable for tests and single-instance deployments where
// no shared store is configured — the same role internal/noop plays for
// finance-platform's other ports. State is lost on restart and not shared
// across processes; use valkey for a multi-instance deployment.
//
// Idle keys are evicted lazily: a bucket untouched for burst/rate seconds
// has fully refilled, so it is indistinguishable from a brand-new one and
// is dropped during a sweep piggybacked on Allow. No goroutine is started,
// so there is nothing to Close.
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
	now       func() time.Time
	lastSweep time.Time
	buckets   map[string]*bucket
	idleTTL   time.Duration
	rate      float64
	policy    ratelimit.Policy
	mu        sync.Mutex
	burst     int
}

// New constructs a Limiter from cfg. Returns an error if cfg fails
// Validate.
func New(cfg ratelimit.Config) (*Limiter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("memory: %w", err)
	}
	return &Limiter{
		rate:    cfg.Rate,
		policy:  cfg.Policy(),
		burst:   cfg.Burst,
		buckets: make(map[string]*bucket),
		now:     time.Now,
		idleTTL: time.Duration(float64(cfg.Burst) / cfg.Rate * float64(time.Second)),
	}, nil
}

// Policy returns the limiter's quota and refill window.
func (l *Limiter) Policy() ratelimit.Policy { return l.policy }

// Allow implements ratelimit.Limiter.
func (l *Limiter) Allow(_ context.Context, key string) (ratelimit.Result, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweep(now)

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
		return ratelimit.Result{
			Allowed:    false,
			Remaining:  0,
			RetryAfter: retryAfter,
			Limit:      l.burst,
			Reset:      l.resetIn(b.tokens),
		}, nil
	}

	b.tokens--
	return ratelimit.Result{Allowed: true, Remaining: int(b.tokens), Limit: l.burst, Reset: l.resetIn(b.tokens)}, nil
}

// Refund implements ratelimit.Refunder.
func (l *Limiter) Refund(_ context.Context, key string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if b, ok := l.buckets[key]; ok {
		b.tokens = min(float64(l.burst), b.tokens+1)
	}
	return nil
}

// resetIn is the time for a bucket holding tokens to refill to burst.
func (l *Limiter) resetIn(tokens float64) time.Duration {
	return time.Duration((float64(l.burst) - tokens) / l.rate * float64(time.Second))
}

// sweep drops buckets idle for at least idleTTL (they have fully refilled,
// so dropping them changes no decision). It runs at most once per idleTTL,
// keeping Allow amortized O(1). Caller must hold l.mu.
func (l *Limiter) sweep(now time.Time) {
	if l.lastSweep.IsZero() {
		l.lastSweep = now
		return
	}
	if now.Sub(l.lastSweep) < l.idleTTL {
		return
	}
	l.lastSweep = now
	for k, b := range l.buckets {
		if now.Sub(b.updatedAt) >= l.idleTTL {
			delete(l.buckets, k)
		}
	}
}
