package nethttp

import (
	"context"
	"crypto/rand"
	"net/http"
)

// RequestIDHeader propagates and echoes the request correlation id.
const RequestIDHeader = "X-Request-Id"

// maxRequestIDLen bounds an inbound id so a caller cannot bloat logs.
const maxRequestIDLen = 128

type ctxKey struct{}

// RequestID assigns a correlation id to each request and echoes it in the
// RequestIDHeader response header. An inbound id is reused only when it is
// safe to log and echo (see ValidRequestID); otherwise a new one is minted.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !ValidRequestID(id) {
			id = rand.Text()
		}
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(WithRequestID(r.Context(), id)))
	})
}

// WithRequestID returns a context carrying id, readable with
// RequestIDFromContext.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// RequestIDFromContext returns the request id, or "" when none is set.
func RequestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)

	return id
}

// ValidRequestID reports whether id is safe to reuse: 1 to 128 characters
// from [A-Za-z0-9._:-]. Anything else (control characters, spaces, very long
// values) could forge log lines or bloat them and is rejected.
func ValidRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for i := range len(id) {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '.', c == '_', c == ':', c == '-':
		default:
			return false
		}
	}

	return true
}
