package gin

import (
	"crypto/rand"

	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/http/nethttp"
)

// RequestID assigns a correlation id to each request and echoes it in the
// X-Request-Id response header. An inbound id is reused only when
// nethttp.ValidRequestID accepts it; otherwise a new one is minted.
//
// The id is stored on the request context under the nethttp key, so
// CorrelationID, nethttp.RequestIDFromContext and outbound clients all read the
// same value. Install it first, ahead of Logger and Recovery.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(nethttp.RequestIDHeader)
		if !nethttp.ValidRequestID(id) {
			id = rand.Text()
		}
		c.Header(nethttp.RequestIDHeader, id)
		c.Request = c.Request.WithContext(nethttp.WithRequestID(c.Request.Context(), id))
		c.Next()
	}
}

// CorrelationID returns the request id set by RequestID, or "" when the
// middleware is not installed.
func CorrelationID(c *gin.Context) string {
	return nethttp.RequestIDFromContext(c.Request.Context())
}
