package ginkit

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit/httpx"
)

// Recovery turns a panic in a downstream handler into a 500 problem carrying
// the correlation id, logs the stack, and keeps the panic value out of the
// body. It delegates to httpx.Config.Recovery, so Logger, Catalog and Debug
// mean the same as in the net/http adapter, and http.ErrAbortHandler is
// re-panicked. Install it after RequestID.
func Recovery(cfg httpx.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg.Recovery(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			c.Request = r
			c.Next()
		})).ServeHTTP(c.Writer, c.Request)
		// After a recovered panic the handler chain is unwound part-way;
		// aborting makes sure no later handler runs.
		c.Abort()
	}
}

// RecoveryWith is Recovery for an API whose errors are not problem details: it
// logs the panic and stack the same way, then calls respond to write the
// response, in place of the 500 problem. respond runs with the request context
// RequestID set, so CorrelationID works, and it must set a 5xx status, typically
// through Abort or Err. The panic value is never passed to it, so it cannot leak
// into the body.
//
// It replaces cfg.PanicWriter. http.ErrAbortHandler is still re-panicked
// without calling respond.
func RecoveryWith(cfg httpx.Config, respond func(c *gin.Context)) gin.HandlerFunc {
	return func(c *gin.Context) {
		perRequest := cfg
		perRequest.PanicWriter = func(http.ResponseWriter, *http.Request) { respond(c) }
		perRequest.Recovery(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			c.Request = r
			c.Next()
		})).ServeHTTP(c.Writer, c.Request)
		c.Abort()
	}
}
