package gin

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// DefaultMaxBodyBytes is the recommended default request body cap (1 MiB).
const DefaultMaxBodyBytes int64 = 1 << 20

// MaxBodySize caps the request body at n bytes. Reading past the cap fails
// with an *http.MaxBytesError, which IsBodyTooLarge recognizes and
// ValidationProblem maps to a 413 problem.
func MaxBodySize(n int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, n)
		c.Next()
	}
}

// MaxBodySizeFunc is MaxBodySize with the cap chosen per request, for an API
// whose routes need different limits, such as small JSON bodies everywhere and
// a larger one on an upload route. limit returns the cap in bytes for the
// request; zero or less leaves that request uncapped.
//
// Wrapping the body twice cannot raise a limit, because the smaller cap still
// sits underneath the larger one. Use one MaxBodySizeFunc and pick the number
// there, for example by c.FullPath(), which is set by the time middleware runs.
func MaxBodySizeFunc(limit func(c *gin.Context) int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if n := limit(c); n > 0 {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, n)
		}
		c.Next()
	}
}

// IsBodyTooLarge reports whether err comes from reading a body over the
// MaxBodySize cap.
func IsBodyTooLarge(err error) bool {
	_, ok := errors.AsType[*http.MaxBytesError](err)

	return ok
}
