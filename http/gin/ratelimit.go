package ginkit

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/ratelimit"
)

const (
	msgTooManyRequests = "too many requests"
	headerRetryAfter   = "Retry-After"
)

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

		if !result.Allowed {
			// Round up: a client that respects Retry-After should never be
			// told to wait less than it actually needs to.
			seconds := int(result.RetryAfter.Seconds())
			if result.RetryAfter%time.Second != 0 {
				seconds++
			}
			c.Header(headerRetryAfter, strconv.Itoa(seconds))
			Abort(c, http.StatusTooManyRequests, msgTooManyRequests)

			return
		}

		c.Next()
	}
}
