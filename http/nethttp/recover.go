package nethttp

import (
	"net/http"
	"runtime/debug"

	"go.ralva.dev/lib/http/rest/problem"
)

// Recovery converts a panic in a downstream handler into a 500 problem and
// logs it with the stack. Put it inside RequestID so the response carries the
// correlation id. http.ErrAbortHandler is re-panicked, as net/http expects,
// so a deliberately aborted response is not turned into a problem body.
//
// Recovery cannot undo a response the handler already started writing; in
// that case the problem body follows the partial output.
func (c Config) Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler { //nolint:errorlint // net/http compares the sentinel by identity
				panic(rec)
			}

			c.handlePanic(w, r, rec)
		}()
		next.ServeHTTP(w, r)
	})
}

// handlePanic logs the recovered value with its stack, then writes the 500
// problem, or hands the response to PanicWriter when one is set.
func (c Config) handlePanic(w http.ResponseWriter, r *http.Request, rec any) {
	c.logger().ErrorContext(r.Context(), "http panic recovered",
		"method", r.Method,
		"path", r.URL.Path,
		problem.CorrelationIDKey, RequestIDFromContext(r.Context()),
		"panic", rec,
		"stack", string(debug.Stack()),
	)

	if c.PanicWriter != nil {
		c.PanicWriter(w, r)

		return
	}

	detail := ""
	if c.Debug {
		detail = "panic recovered; see the server log for the stack"
	}
	WriteProblem(w, r, c.fromStatus(http.StatusInternalServerError, detail).RedactServerError(c.Debug))
}
