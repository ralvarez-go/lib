package ratelimit

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ralvarezdev/ginkit"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/ratelimit"
	"github.com/ralvarezdev/restkit/problem"
)

const (
	msgTooManyRequests = "too many requests"
	headerRateLimit    = "RateLimit"
	headerRatePolicy   = "RateLimit-Policy"
	defaultPolicyName  = "default"
	msgKeyNotResolved  = "rate limit key unavailable"
	msgLimiterDown     = "rate limiter unavailable"

	// failClosedRetryAfter is the Retry-After (seconds) sent with the 503 of
	// a fail-closed limiter outage.
	failClosedRetryAfter = "5"
)

// Options tunes RateLimitWith. The zero value reproduces RateLimit.
type Options struct {
	// RefundWhen, when set, is asked after the handler has run whether the
	// token this request spent should be given back (RefundNotModified for a
	// 304). It only has an effect on a limiter that can refund (it has a
	// Refund(ctx, key) error method, as the ratelimit v0.5.0+ limiters do);
	// a request the limiter denied is never refunded. A failed refund is
	// logged and does not touch the response. The RateLimit response headers
	// were written before the handler ran, so they still show the spend.
	RefundWhen func(*gin.Context) bool
	// PolicyName is the quota-policy identifier used in the RateLimit and
	// RateLimit-Policy headers. Empty means "default". It must be printable
	// ASCII (0x20-0x7E); a name with any other byte falls back to "default".
	PolicyName string
	// Headers turns on the RateLimit and RateLimit-Policy response headers
	// from draft-ietf-httpapi-ratelimit-headers (draft -11, an Internet-Draft,
	// not an RFC). They are only written when the limiter reports
	// Result.Limit > 0.
	Headers bool
	// FailClosed makes a limiter error (e.g. an unreachable backing store)
	// reject the request with 503 and a Retry-After header instead of
	// letting it through. The default (false) fails open. Set it on
	// brute-force-sensitive routes such as login, where a limiter outage must
	// not disable the protection.
	FailClosed bool
}

// refunder is what RefundWhen needs of a limiter; ratelimit.Refunder has the
// same method, asserted structurally so ginkit needs no newer ratelimit.
type refunder interface {
	Refund(ctx context.Context, key string) error
}

// policyProvider is what the Retry-After header needs of a limiter;
// ratelimit.PolicyProvider has the same method, asserted structurally so ginkit
// needs no newer ratelimit.
type policyProvider interface {
	Policy() ratelimit.Policy
}

// RefundNotModified is a RefundWhen predicate for conditional GETs: a request
// answered 304 Not Modified did no real work, so it should not eat into the
// budget meant for requests that did.
func RefundNotModified(c *gin.Context) bool {
	return c.Writer.Status() == http.StatusNotModified
}

// New gates every request by the key key returns, answering 429 with a
// Retry-After header (rounded up to whole seconds) when the limiter denies it.
//
// key returns the limiter key for the request. Its contract: either return a
// key with ok=true, or return ok=false after aborting the request itself
// (e.g. with AbortProblem). If it returns ok=false without aborting, New
// fails closed and aborts with a 500 problem rather than running the handler.
//
// If the limiter itself fails (e.g. its backing store is unreachable), the
// request is allowed through rather than rejected: a limiter outage should not
// take the whole API down. Use RateLimitWith with RateLimitOptions.FailClosed
// to reject instead (503 with Retry-After) on sensitive routes.
func New(
	l ratelimit.Limiter,
	key func(*gin.Context) (string, bool),
) gin.HandlerFunc {
	return With(l, key, Options{})
}

// With is RateLimit with options. When opts.Headers is true and the
// limiter's Result.Limit is positive, every allowed and 429 response carries,
// per draft-ietf-httpapi-ratelimit-headers (draft -11):
//
//	RateLimit-Policy: "default";q=<limit>;w=<window seconds>
//	RateLimit: "default";r=<remaining>;t=<reset seconds>
//
// Reset seconds are rounded up. The w parameter is included only when the
// limiter exposes a Policy() ratelimit.Policy method with a positive window
// (memory and valkey limiters do). A 429 keeps its Retry-After header.
func With(
	l ratelimit.Limiter,
	key func(*gin.Context) (string, bool),
	opts Options,
) gin.HandlerFunc {
	name := sfString(opts.PolicyName)
	canRefund, _ := l.(refunder)
	var window time.Duration
	if p, ok := l.(policyProvider); ok {
		window = p.Policy().Window
	}

	guarded := guard(l, opts.FailClosed)

	return func(c *gin.Context) {
		k, ok := key(c)
		if !ok {
			if !c.IsAborted() {
				ginkit.AbortProblem(c, problem.FromStatus(http.StatusInternalServerError, msgKeyNotResolved))
			}

			return
		}

		result, err := guarded.Allow(c.Request.Context(), k)
		if err != nil {
			// Only a FailClosed limiter returns an error; it already logged it.
			c.Header(ginkit.HeaderRetryAfter, failClosedRetryAfter)
			ginkit.AbortProblem(c, problem.FromStatus(http.StatusServiceUnavailable, msgLimiterDown))

			return
		}
		if result.Degraded {
			// The limiter failed and the request was let through without a
			// decision: no token was spent, so there is nothing to report or refund.
			c.Next()

			return
		}

		if opts.Headers && result.Limit > 0 {
			setRateLimitHeaders(c, name, window, result)
		}

		if !result.Allowed {
			// Round up: a client that respects Retry-After should never be
			// told to wait less than it actually needs to.
			c.Header(ginkit.HeaderRetryAfter, strconv.Itoa(ceilSeconds(result.RetryAfter)))
			ginkit.Abort(c, http.StatusTooManyRequests, msgTooManyRequests)

			return
		}

		c.Next()

		if canRefund != nil && opts.RefundWhen != nil && opts.RefundWhen(c) {
			// The request may be over by now; the refund must not die with it.
			ctx := context.WithoutCancel(c.Request.Context())
			if refundErr := canRefund.Refund(ctx, k); refundErr != nil {
				slog.Warn("ratelimit: Refund failed, token not returned", "err", refundErr)
			}
		}
	}
}

// guard wraps l with the failure policy the options ask for: both policies are
// the same ratelimit wrapper, so the outage is logged in one place, here.
func guard(l ratelimit.Limiter, failClosed bool) *ratelimit.FailPolicyLimiter {
	if failClosed {
		return ratelimit.FailClosed(l, func(_ context.Context, _ string, err error) {
			slog.Error("ratelimit: Allow failed, rejecting request", "err", err)
		})
	}

	return ratelimit.FailOpen(l, func(_ context.Context, _ string, err error) {
		slog.Warn("ratelimit: Allow failed, allowing request through", "err", err)
	})
}

// sfString renders a policy name as an RFC 8941 sf-string (double-quoted). Only
// printable ASCII (0x20-0x7E) is representable; '"' and '\' are
// backslash-escaped. An empty or otherwise invalid name falls back to
// "default" and is logged once, at construction.
func sfString(name string) string {
	if name == "" {
		return strconv.Quote(defaultPolicyName)
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := range len(name) {
		ch := name[i]
		if ch < 0x20 || ch > 0x7E {
			slog.Warn("ratelimit: invalid PolicyName, using default", "policy", defaultPolicyName)

			return strconv.Quote(defaultPolicyName)
		}
		if ch == '"' || ch == '\\' {
			b.WriteByte('\\')
		}
		b.WriteByte(ch)
	}
	b.WriteByte('"')

	return b.String()
}

// ceilSeconds rounds d up to whole seconds; non-positive durations are 0.
func ceilSeconds(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	seconds := int(d / time.Second)
	if d%time.Second != 0 {
		seconds++
	}

	return seconds
}

// setRateLimitHeaders writes the draft -11 RateLimit-Policy and RateLimit
// headers for one decision.
func setRateLimitHeaders(
	c *gin.Context,
	name string,
	window time.Duration,
	result ratelimit.Result,
) {
	policy := name + ";q=" + strconv.Itoa(result.Limit)
	if window > 0 {
		policy += ";w=" + strconv.Itoa(ceilSeconds(window))
	}
	c.Header(headerRatePolicy, policy)
	c.Header(
		headerRateLimit,
		name+";r="+strconv.Itoa(result.Remaining)+";t="+strconv.Itoa(ceilSeconds(result.Reset)),
	)
}
