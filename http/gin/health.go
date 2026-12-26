package gin

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/http/nethttp"
)

// DefaultReadinessTimeout is the recommended per-check readiness timeout.
const DefaultReadinessTimeout = 3 * time.Second

// Check reports whether a dependency is ready. It is nethttp.Check, so a check
// written for the net/http adapter also works here.
type Check = nethttp.Check

// Health returns a liveness handler: the process is up, so it always answers
// 200 with "ok" and performs no checks. See nethttp.Health.
func Health() gin.HandlerFunc {
	return adaptHTTP(nethttp.Health())
}

// Readiness returns a readiness handler: it runs the named checks and answers
// 200 when all pass, or 503 with the failures. See nethttp.Readiness.
func Readiness(checks map[string]Check) gin.HandlerFunc {
	return adaptHTTP(nethttp.Readiness(checks))
}

// ReadinessWithTimeout is Readiness with an explicit per-check timeout. See
// nethttp.ReadinessWithTimeout.
func ReadinessWithTimeout(timeout time.Duration, checks map[string]Check) gin.HandlerFunc {
	return adaptHTTP(nethttp.ReadinessWithTimeout(timeout, checks))
}

// adaptHTTP runs a net/http handler as a gin handler.
func adaptHTTP(h http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		h.ServeHTTP(c.Writer, c.Request)
	}
}
