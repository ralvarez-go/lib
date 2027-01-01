package nethttp

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"go.ralva.dev/lib/http/rest/problem"
)

const headerContentType = "Content-Type"

// Config holds the shared settings of the problem writer and Recovery. The
// zero value is usable: it logs to slog.Default, hides 5xx detail and emits
// about:blank problem types.
type Config struct {
	// Logger receives server-side error and panic records. Nil means
	// slog.Default().
	Logger *slog.Logger
	// Catalog, when set, supplies per-status problem types and titles for
	// problems Config builds itself (recovery, WriteError). Nil means
	// about:blank.
	Catalog *problem.Catalog
	// PanicWriter, when set, writes the client's response to a recovered panic
	// in place of the default 500 problem, for a service whose error bodies are
	// not problem details. It runs after the panic and its stack have been
	// logged, and must set a 5xx status itself. The request id is available from
	// RequestIDFromContext(r.Context()). It is not called for
	// http.ErrAbortHandler, which is re-panicked.
	PanicWriter func(w http.ResponseWriter, r *http.Request)
	// Debug lets 5xx detail reach the client. Leave it off in production.
	Debug bool
}

func (c Config) logger() *slog.Logger {
	if c.Logger == nil {
		return slog.Default()
	}

	return c.Logger
}

func (c Config) fromStatus(status int, detail string) problem.Problem {
	if c.Catalog != nil {
		return c.Catalog.FromStatus(status, detail)
	}

	return problem.FromStatus(status, detail)
}

// WriteProblem writes p as application/problem+json with p.Status as the HTTP
// status (500 when zero). It stamps Instance with the request path and the
// correlation id from the request context unless p already carries them.
func WriteProblem(w http.ResponseWriter, r *http.Request, p problem.Problem) {
	if p.Status == 0 {
		p.Status = http.StatusInternalServerError
	}
	if p.Instance == "" {
		p.Instance = r.URL.Path
	}
	if p.CorrelationID() == "" {
		p = p.WithCorrelationID(RequestIDFromContext(r.Context()))
	}

	// Encode before committing the status so a marshal failure can still be
	// reported as a 500 instead of a truncated body.
	body, err := json.Marshal(p)
	if err != nil {
		p = problem.FromStatus(http.StatusInternalServerError, "")
		p.Instance = r.URL.Path
		body, _ = json.Marshal(p) //nolint:errchkjson // fixed problem of plain strings cannot fail
	}

	w.Header().Set(headerContentType, problem.ContentType)
	w.WriteHeader(p.Status)
	_, _ = w.Write(append(body, '\n'))
}

// WriteError logs err with the request context and writes a problem for
// status. A client error (below 500) uses err's text as the detail unless
// detail is given; pass a detail when err may echo internals. A 5xx detail is
// replaced by a generic message unless c.Debug is set.
func (c Config) WriteError(w http.ResponseWriter, r *http.Request, status int, detail string, err error) {
	level := slog.LevelWarn
	if status >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	c.logger().Log(r.Context(), level, "http error",
		"status", status,
		"method", r.Method,
		"path", r.URL.Path,
		problem.CorrelationIDKey, RequestIDFromContext(r.Context()),
		"error", err,
	)

	if detail == "" && err != nil {
		detail = err.Error()
	}
	WriteProblem(w, r, c.fromStatus(status, detail).RedactServerError(c.Debug))
}
