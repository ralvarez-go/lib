package nethttp

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"go.ralva.dev/lib/lifecycle"
)

// ServerConfig configures a [Server]: an http.Server with the package's
// middleware, the standard probe and metrics endpoints, and lifecycle-driven
// shutdown. The zero value is usable; it serves on ":http" with the default
// timeouts and no problem catalog.
//
//nolint:govet // fieldalignment wants a different order for 8 bytes of padding; this order reads top-down.
type ServerConfig struct {
	// Name labels log lines, for example "uns-rest". Empty falls back to the
	// lifecycle default ("http").
	Name string

	// Addr is the listen address. Empty falls back to ":http", or ":https"
	// when TLS is on.
	Addr string

	// Logger receives request, panic and lifecycle records. When Problems
	// carries no Logger, this one is used for problem responses too.
	Logger *slog.Logger

	// Problems configures the problem writer and panic recovery: the catalog
	// of problem types, the debug switch and the optional PanicWriter.
	Problems Config

	// Metrics, when non-nil, is mounted at GET /metrics. The package serves
	// whatever handler it is given; it does not import a metrics client.
	Metrics http.Handler

	// Handler, when non-nil, is mounted at / for every path the standard
	// endpoints do not claim. Use it when the application's router comes from
	// another package (a Connect mux, an MCP handler); otherwise register the
	// routes on [Server.Mux] and leave this nil.
	Handler http.Handler

	// Readiness, when non-empty, mounts GET /readyz with these checks. Nil or
	// empty leaves the route unregistered.
	Readiness map[string]Check

	// TLSConfig is the certificate and policy used when TLS is on.
	TLSConfig *tls.Config

	// OnListening runs once the listener is bound, with the address it chose.
	// It is how a caller or a test learns the port of ":0".
	OnListening func(net.Addr)

	// Timeouts fills the server's zero I/O timeouts. Every field left zero
	// takes the lifecycle default, so a Server always has a header timeout.
	Timeouts lifecycle.Timeouts

	// ShutdownTimeout bounds the graceful shutdown. Zero or negative means
	// lifecycle.DefaultShutdownTimeout.
	ShutdownTimeout time.Duration

	// TLS serves HTTPS with TLSConfig, which must carry a certificate.
	TLS bool
}

// Server is a net/http server wired with [RequestID], [Config.Recovery],
// liveness and optional readiness and metrics endpoints.
//
// The handler built by [NewServer] delegates to the mux returned by [Mux], so
// routes registered after construction are served. Register them before
// [Server.Serve] starts accepting.
//
//nolint:govet // fieldalignment cannot see that cfg is held by value; this shape is the point.
type Server struct {
	cfg  ServerConfig
	mux  *http.ServeMux
	http *http.Server
}

// NewServer builds a Server: a mux carrying GET /healthz (and GET /readyz and
// GET /metrics when configured), wrapped in RequestID and Recovery.
func NewServer(cfg ServerConfig) *Server {
	problems := cfg.Problems
	if problems.Logger == nil {
		problems.Logger = cfg.Logger
	}

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", Health())
	if len(cfg.Readiness) > 0 {
		mux.Handle("GET /readyz", Readiness(cfg.Readiness))
	}
	if cfg.Metrics != nil {
		mux.Handle("GET /metrics", cfg.Metrics)
	}
	if cfg.Handler != nil {
		mux.Handle("/", cfg.Handler)
	}

	defaults := lifecycle.DefaultTimeouts()
	return &Server{
		cfg: cfg,
		mux: mux,
		http: &http.Server{
			Addr:              cfg.Addr,
			Handler:           RequestID(problems.Recovery(mux)),
			TLSConfig:         cfg.TLSConfig,
			ReadHeaderTimeout: defaults.ReadHeaderTimeout,
			ReadTimeout:       defaults.ReadTimeout,
			WriteTimeout:      defaults.WriteTimeout,
			IdleTimeout:       defaults.IdleTimeout,
		},
	}
}

// Mux returns the router the server serves. Register the application's routes
// on it; the standard probe and metrics routes are already there.
func (s *Server) Mux() *http.ServeMux {
	return s.mux
}

// Handler returns the final handler, middleware included. It is what the
// underlying http.Server uses, and what a test can drive with httptest.
func (s *Server) Handler() http.Handler {
	return s.http.Handler
}

// HTTPServer returns the underlying server, for a caller that needs to set a
// field this package does not expose.
func (s *Server) HTTPServer() *http.Server {
	return s.http
}

// Serve binds the configured address and serves until ctx is canceled. The
// bind happens synchronously, so a bind failure is returned instead of being
// logged while the process idles; shutdown is graceful within the configured
// budget. See [lifecycle.Serve] for the exact contract.
func (s *Server) Serve(ctx context.Context) error {
	err := lifecycle.Serve(ctx, s.http, lifecycle.Config{
		Name:            s.cfg.Name,
		Logger:          s.cfg.Logger,
		ShutdownTimeout: s.cfg.ShutdownTimeout,
		TLS:             s.cfg.TLS,
		Timeouts:        s.cfg.timeouts(),
		OnListening:     s.cfg.OnListening,
	})
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

// timeouts overlays the caller's non-zero timeouts on the lifecycle defaults,
// so a partially configured Server still gets a header timeout.
func (c ServerConfig) timeouts() lifecycle.Timeouts {
	t := lifecycle.DefaultTimeouts()
	if c.Timeouts.ReadHeaderTimeout > 0 {
		t.ReadHeaderTimeout = c.Timeouts.ReadHeaderTimeout
	}
	if c.Timeouts.ReadTimeout > 0 {
		t.ReadTimeout = c.Timeouts.ReadTimeout
	}
	if c.Timeouts.WriteTimeout > 0 {
		t.WriteTimeout = c.Timeouts.WriteTimeout
	}
	if c.Timeouts.IdleTimeout > 0 {
		t.IdleTimeout = c.Timeouts.IdleTimeout
	}

	return t
}
