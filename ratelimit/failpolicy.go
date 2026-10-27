package ratelimit

import (
	"context"
	"errors"
	"fmt"
)

// ErrLimiterUnavailable wraps the error of a limiter that could not decide
// (its backing store is unreachable), as a FailClosed limiter returns it, so a
// caller can tell an outage (answer 503) from a spent limit (answer 429) with
// errors.Is. The limiter's own error is wrapped too.
var ErrLimiterUnavailable = errors.New("ratelimit: limiter unavailable")

// failMode is what a FailPolicyLimiter does with a limiter error.
type failMode uint8

const (
	// modeOpen lets the request through.
	modeOpen failMode = iota
	// modeClosed reports the outage to the caller.
	modeClosed
)

// FailOpen wraps l so a limiter failure lets the request through instead of
// surfacing as an error: when l.Allow returns an error, the wrapper calls
// onError and returns an allowed Result with Degraded set (every other field
// zero, so Limit is "unknown") and a nil error. The limit then guards against
// runaway clients and floods, not against a determined caller during an outage
// of the backing store. Use it where a limiter outage must not take a feature
// down (sending a password-reset mail, an API route).
//
// onError may be nil. It receives the context and key Allow was called with and
// the limiter's error, and is the place to log or count the outage.
//
// The wrapper keeps the optional capabilities of l that callers assert for:
// Refund forwards to l when it is a Refunder (and is a no-op otherwise), and
// Policy forwards to l when it has one (and is the zero Policy otherwise). A
// caller that refunds should skip it for a Degraded Result: no token was spent.
// l must not be nil.
func FailOpen(l Limiter, onError func(ctx context.Context, key string, err error)) *FailPolicyLimiter {
	return &FailPolicyLimiter{limiter: l, onError: onError, mode: modeOpen}
}

// FailClosed wraps l so a limiter failure is reported to the caller as an error
// matching ErrLimiterUnavailable, after calling onError, instead of an
// allow. Use it where the limit is the protection (a brute-forceable login),
// and answer the error with 503 rather than 429. It is the same wrapper as
// FailOpen with the other policy: the same onError hook, Refund and Policy.
// A limiter that is not wrapped already reports its error to the caller; what
// FailClosed adds is the sentinel and the single place that logs the outage.
func FailClosed(l Limiter, onError func(ctx context.Context, key string, err error)) *FailPolicyLimiter {
	return &FailPolicyLimiter{limiter: l, onError: onError, mode: modeClosed}
}

// FailPolicyLimiter is the Limiter FailOpen and FailClosed return. It is
// exported so callers can use Refund and Policy without asserting for them.
type FailPolicyLimiter struct {
	limiter Limiter
	onError func(ctx context.Context, key string, err error)
	mode    failMode
}

// Allow implements Limiter.
func (f *FailPolicyLimiter) Allow(ctx context.Context, key string) (Result, error) {
	result, err := f.limiter.Allow(ctx, key)
	if err == nil {
		return result, nil
	}
	if f.onError != nil {
		f.onError(ctx, key, err)
	}
	if f.mode == modeClosed {
		return Result{}, fmt.Errorf("%w: %w", ErrLimiterUnavailable, err)
	}

	return Result{Allowed: true, Degraded: true}, nil
}

// Refund implements Refunder by forwarding to the wrapped limiter when it can
// refund.
func (f *FailPolicyLimiter) Refund(ctx context.Context, key string) error {
	if r, ok := f.limiter.(Refunder); ok {
		if err := r.Refund(ctx, key); err != nil {
			return fmt.Errorf("ratelimit: refund: %w", err)
		}
	}

	return nil
}

// Policy returns the wrapped limiter's Policy, or the zero Policy when it has
// none.
func (f *FailPolicyLimiter) Policy() Policy {
	if p, ok := f.limiter.(interface{ Policy() Policy }); ok {
		return p.Policy()
	}

	return Policy{}
}
