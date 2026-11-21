// Package mcphttp is the HTTP skeleton every MCP server built on the go-sdk
// ends up writing: a mux with the MCP handler on /mcp behind an ordered chain
// of middleware, an unauthenticated /healthz a container probe can reach, a
// header timeout and a graceful shutdown.
//
// The order is the point. Guards that cost nothing (httpguard.HostGuard, the
// SDK's cross-origin protection, a per-address httpguard.RateLimit) run before
// the token is verified, so a rebinding Host or a flood of invalid tokens never
// reaches the backend; the per-caller limit runs after, keyed by the verified
// user. Config.Before, Auth and After are those three stages.
package mcphttp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"go.ralva.dev/lib/lifecycle"
)

const (
	// DefaultPath is where the MCP handler is mounted.
	DefaultPath = "/mcp"
	// DefaultHealthPath is the probe endpoint. It is outside every guard: a
	// container healthcheck has no allowed Host, no token and no quota.
	DefaultHealthPath = "/healthz"
	// DefaultReadHeaderTimeout bounds how long a client may take to send its
	// headers.
	DefaultReadHeaderTimeout = 10 * time.Second
	// DefaultShutdownTimeout bounds the wait for in-flight requests.
	DefaultShutdownTimeout = 10 * time.Second
)

// Middleware wraps a handler. httpguard's guards have this shape.
type Middleware = func(http.Handler) http.Handler

// Config configures Handler and Serve.
type Config struct {
	// Logger receives the server's lifecycle log. Nil means slog.Default().
	Logger *slog.Logger
	// MCP is the handler to serve, for example mcp.NewStreamableHTTPHandler(...).
	MCP http.Handler
	// Auth verifies the caller, typically auth.RequireBearerToken(verifier, opts).
	// Nil serves MCP without authentication, which is only right behind
	// something that already authenticates.
	Auth Middleware
	// Name labels the server in the log. Empty means "mcp".
	Name string
	// Addr is the host:port to listen on. Serve needs it; Handler ignores it.
	Addr string
	// Path is where MCP is mounted. Empty means DefaultPath.
	Path string
	// HealthPath is the probe endpoint. Empty means DefaultHealthPath.
	HealthPath string
	// Before are the middleware that run ahead of Auth, outermost first.
	Before []Middleware
	// After are the middleware that run behind Auth, outermost first, for what
	// needs the verified caller (a per-user rate limit).
	After []Middleware
	// ReadHeaderTimeout and ShutdownTimeout default to the package constants.
	ReadHeaderTimeout time.Duration
	ShutdownTimeout   time.Duration
}

// Handler is the mux Serve serves: cfg.MCP behind Before, Auth and After on
// cfg.Path, and an open probe on cfg.HealthPath.
func Handler(cfg Config) http.Handler {
	path := cfg.Path
	if path == "" {
		path = DefaultPath
	}
	health := cfg.HealthPath
	if health == "" {
		health = DefaultHealthPath
	}

	h := cfg.MCP
	for _, wrap := range slices.Backward(cfg.After) {
		h = wrap(h)
	}
	if cfg.Auth != nil {
		h = cfg.Auth(h)
	}
	for _, wrap := range slices.Backward(cfg.Before) {
		h = wrap(h)
	}

	mux := http.NewServeMux()
	mux.Handle(path, h)
	mux.HandleFunc(health, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	return mux
}

// Serve runs the server on cfg.Addr until ctx ends, then shuts it down
// gracefully. A bind failure is an error, not an idle process.
func Serve(ctx context.Context, cfg Config) error {
	if cfg.Addr == "" {
		return errors.New("mcphttp: a listen address is required")
	}
	if cfg.MCP == nil {
		return errors.New("mcphttp: an MCP handler is required")
	}
	readHeader := cfg.ReadHeaderTimeout
	if readHeader <= 0 {
		readHeader = DefaultReadHeaderTimeout
	}
	shutdown := cfg.ShutdownTimeout
	if shutdown <= 0 {
		shutdown = DefaultShutdownTimeout
	}
	name := cfg.Name
	if name == "" {
		name = "mcp"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	srv := &http.Server{Addr: cfg.Addr, Handler: Handler(cfg), ReadHeaderTimeout: readHeader}
	if err := lifecycle.Serve(
		ctx,
		srv,
		lifecycle.Config{Logger: logger, Name: name, ShutdownTimeout: shutdown},
	); err != nil {
		return fmt.Errorf("mcphttp: serve %s: %w", name, err)
	}

	return nil
}
