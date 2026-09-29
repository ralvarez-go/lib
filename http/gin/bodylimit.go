package ginkit

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// MaxBodySize caps the request body at n bytes. Reading past the cap fails
// with an *http.MaxBytesError, which IsBodyTooLarge recognizes and
// ValidationProblem maps to a 413 problem.
func MaxBodySize(n int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, n)
		c.Next()
	}
}

// IsBodyTooLarge reports whether err comes from reading a body over the
// MaxBodySize cap.
func IsBodyTooLarge(err error) bool {
	var tooLarge *http.MaxBytesError

	return errors.As(err, &tooLarge)
}
