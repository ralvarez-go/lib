package lifecycle

import (
	"net/http"
	"time"
)

// Default I/O timeouts, in seconds, for [DefaultTimeouts].
const (
	defaultReadHeaderTimeout = 10 * time.Second
	defaultReadTimeout       = 30 * time.Second
	defaultWriteTimeout      = 60 * time.Second
	defaultIdleTimeout       = 120 * time.Second
)

// Timeouts bounds a net/http server's I/O. The zero value leaves the server's
// own field untouched.
type Timeouts struct {
	// ReadHeaderTimeout bounds how long a client may take to send request
	// headers. This is the one worth setting on every server: it is what stops
	// a Slowloris connection from holding a slot indefinitely.
	ReadHeaderTimeout time.Duration

	// ReadTimeout bounds reading a whole request, headers and body.
	ReadTimeout time.Duration

	// WriteTimeout bounds writing a whole response.
	WriteTimeout time.Duration

	// IdleTimeout bounds how long a keep-alive connection may sit idle.
	IdleTimeout time.Duration
}

// DefaultTimeouts is a conservative set for an API behind a reverse proxy: a
// tight header timeout, generous read/write room for uploads and exports, and a
// two-minute idle window.
func DefaultTimeouts() Timeouts {
	return Timeouts{
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		ReadTimeout:       defaultReadTimeout,
		WriteTimeout:      defaultWriteTimeout,
		IdleTimeout:       defaultIdleTimeout,
	}
}

// applyTo fills srv's zero timeout fields from t, so a field already set on the
// server wins and t only supplies what is missing.
func (t Timeouts) applyTo(srv *http.Server) {
	if srv.ReadHeaderTimeout == 0 {
		srv.ReadHeaderTimeout = t.ReadHeaderTimeout
	}
	if srv.ReadTimeout == 0 {
		srv.ReadTimeout = t.ReadTimeout
	}
	if srv.WriteTimeout == 0 {
		srv.WriteTimeout = t.WriteTimeout
	}
	if srv.IdleTimeout == 0 {
		srv.IdleTimeout = t.IdleTimeout
	}
}
