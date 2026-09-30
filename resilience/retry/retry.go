// Package retry runs a function until it succeeds, fails permanently, runs
// out of attempts or the context ends, waiting between attempts according to
// a [backoff.Strategy].
package retry

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ralvarezdev/resilience/backoff"
)

// DefaultMaxAttempts is used when [Policy.MaxAttempts] is zero.
const DefaultMaxAttempts = 3

// Policy configures [Do] and [DoErr]. The zero value retries every error
// except context cancellation, up to [DefaultMaxAttempts] attempts, with the
// [backoff.Default] strategy.
type Policy struct {
	// Backoff computes the wait after each failed attempt. Nil selects
	// [backoff.Default].
	Backoff backoff.Strategy

	// Retryable reports whether err is worth another attempt. Nil retries
	// everything except [context.Canceled]; a [context.DeadlineExceeded] from
	// PerAttemptTimeout is retried. [Permanent] errors and an ended parent
	// context always stop the loop, whatever Retryable says.
	Retryable func(err error) bool

	// OnRetry, when set, is called before each wait with the number of the
	// attempt that just failed, its error and the delay about to be slept.
	OnRetry func(attempt int, err error, delay time.Duration)

	// Sleep waits for d or until ctx ends, returning ctx's error in the
	// latter case. Nil uses a timer. Inject a fake in tests.
	Sleep func(ctx context.Context, d time.Duration) error

	// MaxAttempts is the total number of calls, including the first. Zero
	// means [DefaultMaxAttempts]; a negative value means unlimited (until the
	// context ends or the error is not retryable).
	MaxAttempts int

	// PerAttemptTimeout, when positive, bounds every call through the context
	// passed to the function.
	PerAttemptTimeout time.Duration
}

type permanentError struct{ err error }

type afterError struct {
	err   error
	delay time.Duration
}

// Error is returned by [Do] and [DoErr] when the function never succeeded.
// Unwrap exposes the last error, so errors.Is and errors.As see through it.
// When the context ended while waiting, Err joins the context error with the
// last function error, so errors.Is(err, context.Canceled) holds as well.
type Error struct {
	// Err is the last error (joined with the context error when the context
	// ended between attempts).
	Err error

	// Attempts is the number of times the function was called.
	Attempts int
}

// Error implements error.
func (e *Error) Error() string {
	return fmt.Sprintf("retry: gave up after %d attempt(s): %v", e.Attempts, e.Err)
}

// Unwrap returns the last error.
func (e *Error) Unwrap() error { return e.Err }

func (p *permanentError) Error() string { return p.err.Error() }
func (p *permanentError) Unwrap() error { return p.err }

func (a *afterError) Error() string { return a.err.Error() }
func (a *afterError) Unwrap() error { return a.err }

// Permanent marks err as not worth retrying: the loop stops immediately and
// returns it inside an [*Error]. It is transparent to errors.Is and
// errors.As. Permanent(nil) is nil.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

// After attaches a server-provided wait (for example an HTTP Retry-After) to
// err. The next wait is the larger of d and the backoff delay. A negative d
// is ignored. After(nil, d) is nil.
func After(err error, d time.Duration) error {
	if err == nil {
		return nil
	}
	return &afterError{err: err, delay: d}
}

// Do calls fn until it returns a nil error and returns its value. fn receives
// the 1-based attempt number and a context that carries PerAttemptTimeout.
// On failure the returned error is an [*Error]; if ctx ends before the first
// call, ctx's error is returned as is. Panics in fn are not recovered.
func Do[T any]( //nolint:ireturn // generic result type
	ctx context.Context,
	policy Policy,
	fn func(ctx context.Context, attempt int) (T, error),
) (T, error) {
	var zero T
	limit := policy.MaxAttempts
	if limit == 0 {
		limit = DefaultMaxAttempts
	}
	strategy := policy.Backoff
	if strategy == nil {
		strategy = backoff.Default()
	}
	sleep := policy.Sleep
	if sleep == nil {
		sleep = sleepContext
	}

	var last error
	for attempt := 1; ; attempt++ {
		if ctxErr := ctx.Err(); ctxErr != nil {
			if last == nil {
				return zero, ctxErr //nolint:wrapcheck // nothing ran yet; the caller's own context error
			}
			return zero, &Error{Attempts: attempt - 1, Err: errors.Join(ctxErr, last)}
		}

		val, err := callOnce(ctx, policy.PerAttemptTimeout, attempt, fn)
		if err == nil {
			return val, nil
		}
		last = err

		if !policy.retryable(ctx, err) || (limit > 0 && attempt >= limit) {
			if ctxErr := ctx.Err(); ctxErr != nil && !errors.Is(err, ctxErr) {
				err = errors.Join(ctxErr, err)
			}
			return zero, &Error{Attempts: attempt, Err: err}
		}

		delay := strategy.Next(attempt)
		if hint, ok := hintOf(err); ok {
			delay = max(delay, hint)
		}
		if policy.OnRetry != nil {
			policy.OnRetry(attempt, err, delay)
		}
		if sleepErr := sleep(ctx, delay); sleepErr != nil {
			return zero, &Error{Attempts: attempt, Err: errors.Join(sleepErr, err)}
		}
	}
}

// DoErr is [Do] for functions that return only an error.
func DoErr(
	ctx context.Context,
	policy Policy,
	fn func(ctx context.Context, attempt int) error,
) error {
	_, err := Do(ctx, policy, func(ctx context.Context, attempt int) (struct{}, error) {
		return struct{}{}, fn(ctx, attempt)
	})
	return err
}

func (p Policy) retryable(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	if _, ok := errors.AsType[*permanentError](err); ok {
		return false
	}
	if p.Retryable != nil {
		return p.Retryable(err)
	}
	return !errors.Is(err, context.Canceled)
}

func hintOf(err error) (time.Duration, bool) {
	if a, ok := errors.AsType[*afterError](err); ok && a.delay > 0 {
		return a.delay, true
	}
	return 0, false
}

func callOnce[T any]( //nolint:ireturn // generic result type
	ctx context.Context,
	timeout time.Duration,
	attempt int,
	fn func(ctx context.Context, attempt int) (T, error),
) (T, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	return fn(ctx, attempt)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err() //nolint:wrapcheck // the caller wraps it in *Error
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // the caller wraps it in *Error
	case <-t.C:
		return nil
	}
}
