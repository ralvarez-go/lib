package ratelimit

import (
	"context"
	"fmt"
)

// FailOpen wraps l so a limiter failure lets the request through instead of
// surfacing as an error: when l.Allow returns an error, the wrapper returns an
// allowed Result (every other field zero, so Limit is "unknown") and a nil
// error, after calling onError. The limit then guards against runaway clients
// and floods, not against a determined caller during an outage of the backing
// store. Use it where a limiter outage must not take a feature down (sending a
// password-reset mail, an API route); where the limit is the protection (a
// brute-forceable login), handle the error and fail closed yourself.
//
// onError may be nil. It receives the context and key Allow was called with and
// the limiter's error, and is the place to log or count the outage.
//
// The wrapper keeps the optional capabilities of l that callers assert for:
// Refund forwards to l when it is a Refunder (and is a no-op otherwise), and
// Policy forwards to l when it has one (and is the zero Policy otherwise).
// l must not be nil.
func FailOpen(l Limiter, onError func(ctx context.Context, key string, err error)) *FailOpenLimiter {
	return &FailOpenLimiter{limiter: l, onError: onError}
}

// FailOpenLimiter is the Limiter FailOpen returns. It is exported so callers
// can use Refund and Policy without asserting for them.
type FailOpenLimiter struct {
	limiter Limiter
	onError func(ctx context.Context, key string, err error)
}

// Allow implements Limiter.
func (f *FailOpenLimiter) Allow(ctx context.Context, key string) (Result, error) {
	result, err := f.limiter.Allow(ctx, key)
	if err != nil {
		if f.onError != nil {
			f.onError(ctx, key, err)
		}

		return Result{Allowed: true}, nil
	}

	return result, nil
}

// Refund implements Refunder by forwarding to the wrapped limiter when it can
// refund.
func (f *FailOpenLimiter) Refund(ctx context.Context, key string) error {
	if r, ok := f.limiter.(Refunder); ok {
		if err := r.Refund(ctx, key); err != nil {
			return fmt.Errorf("ratelimit: refund: %w", err)
		}
	}

	return nil
}

// Policy returns the wrapped limiter's Policy, or the zero Policy when it has
// none.
func (f *FailOpenLimiter) Policy() Policy {
	if p, ok := f.limiter.(interface{ Policy() Policy }); ok {
		return p.Policy()
	}

	return Policy{}
}
