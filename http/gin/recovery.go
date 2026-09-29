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
