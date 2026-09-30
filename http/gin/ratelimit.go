package ginkit

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/ratelimit"
)

const (
	msgTooManyRequests = "too many requests"
	headerRetryAfter   = "Retry-After"
	headerRateLimit    = "RateLimit"
	headerRatePolicy   = "RateLimit-Policy"
	defaultPolicyName  = "default"
)

// RateLimitOptions tunes RateLimitWith. The zero value reproduces RateLimit.
type RateLimitOptions struct {
	// PolicyName is the quota-policy identifier used in the RateLimit and
	// RateLimit-Policy headers. Empty means "default".
	PolicyName string
	// Headers turns on the RateLimit and RateLimit-Policy response headers
	// from draft-ietf-httpapi-ratelimit-headers (draft -11, an Internet-Draft,
	// not an RFC). They are only written when the limiter reports
	// Result.Limit > 0.
	Headers bool
}

// RateLimit gates every request by the key key returns, answering 429 with a
// Retry-After header (rounded up to whole seconds) when the limiter denies it.
//
// key returns the limiter key for the request. When it returns ok=false it
// must already have responded to (and aborted) the request; RateLimit then
// just returns.
//
// If the limiter itself fails (e.g. its backing store is unreachable), the
// request is allowed through rather than rejected: a limiter outage should not
// take the whole API down.
func RateLimit(
	l ratelimit.Limiter,
	key func(*gin.Context) (string, bool),
) gin.HandlerFunc {
	return RateLimitWith(l, key, RateLimitOptions{})
}

// RateLimitWith is RateLimit with options. When opts.Headers is true and the
// limiter's Result.Limit is positive, every allowed and 429 response carries,
// per draft-ietf-httpapi-ratelimit-headers (draft -11):
//
//	RateLimit-Policy: "default";q=<limit>;w=<window seconds>
//	RateLimit: "default";r=<remaining>;t=<reset seconds>
//
// Reset seconds are rounded up. The w parameter is included only when the
// limiter exposes a Policy() ratelimit.Policy method with a positive window
// (memory and valkey limiters do). A 429 keeps its Retry-After header.
func RateLimitWith(
	l ratelimit.Limiter,
	key func(*gin.Context) (string, bool),
	opts RateLimitOptions,
) gin.HandlerFunc {
	name := opts.PolicyName
	if name == "" {
		name = defaultPolicyName
	}
	var window time.Duration
	if p, ok := l.(interface{ Policy() ratelimit.Policy }); ok {
		window = p.Policy().Window
	}

	return func(c *gin.Context) {
		k, ok := key(c)
		if !ok {
			return
		}

		result, err := l.Allow(c.Request.Context(), k)
		if err != nil {
			slog.Warn("ratelimit: Allow failed, allowing request through", "err", err)
			c.Next()

			return
		}

		if opts.Headers && result.Limit > 0 {
			setRateLimitHeaders(c, name, window, result)
		}

		if !result.Allowed {
			// Round up: a client that respects Retry-After should never be
			// told to wait less than it actually needs to.
			c.Header(headerRetryAfter, strconv.Itoa(ceilSeconds(result.RetryAfter)))
			Abort(c, http.StatusTooManyRequests, msgTooManyRequests)

			return
		}

		c.Next()
	}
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
	quoted := strconv.Quote(strings.ToValidUTF8(name, ""))
	policy := quoted + ";q=" + strconv.Itoa(result.Limit)
	if window > 0 {
		policy += ";w=" + strconv.Itoa(ceilSeconds(window))
	}
	c.Header(headerRatePolicy, policy)
	c.Header(
		headerRateLimit,
		quoted+";r="+strconv.Itoa(result.Remaining)+";t="+strconv.Itoa(ceilSeconds(result.Reset)),
	)
}
