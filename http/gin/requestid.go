package ginkit

import (
	"crypto/rand"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit/httpx"
)

// RequestID assigns a correlation id to each request and echoes it in the
// X-Request-Id response header. An inbound id is reused only when
// httpx.ValidRequestID accepts it; otherwise a new one is minted.
//
// The id is stored on the request context under the httpx key, so
// CorrelationID, httpx.RequestIDFromContext and outbound clients all read the
// same value. Install it first, ahead of Logger and Recovery.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(httpx.RequestIDHeader)
		if !httpx.ValidRequestID(id) {
			id = rand.Text()
		}
		c.Header(httpx.RequestIDHeader, id)
		c.Request = c.Request.WithContext(httpx.WithRequestID(c.Request.Context(), id))
		c.Next()
	}
}

// CorrelationID returns the request id set by RequestID, or "" when the
// middleware is not installed.
func CorrelationID(c *gin.Context) string {
	return httpx.RequestIDFromContext(c.Request.Context())
}
