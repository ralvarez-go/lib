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
	"net/url"
	"slices"
	"strings"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"go.ralva.dev/lib/lifecycle"
)

const (
	// DefaultPath is where the MCP handler is mounted.
	DefaultPath = "/mcp"
	// DefaultReadOnlyPath is where an optional read-only MCP handler is mounted.
	DefaultReadOnlyPath = "/mcp/readonly"
	// DefaultProtectedResourcePath is the RFC 9728 OAuth Protected Resource
	// Metadata endpoint mounted when Config.ProtectedResource is set.
	DefaultProtectedResourcePath = "/.well-known/oauth-protected-resource"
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

// BearerAuthConfig configures BearerAuth.
type BearerAuthConfig struct {
	// Verifier validates the bearer token on each request. Required.
	Verifier sdkauth.TokenVerifier
	// ResourceMetadataURL is advertised in 401 WWW-Authenticate challenges for
	// RFC 9728 discovery.
	ResourceMetadataURL string
	// Scopes lists the OAuth scopes required on the endpoint.
	Scopes []string
	// ClockSkew bounds tolerance applied to TokenInfo.Expiration.
	ClockSkew time.Duration
	// AllowMissingExpiration permits tokens without an expiration (such as PATs).
	AllowMissingExpiration bool
}

// BearerAuth returns bearer authentication middleware wired with RFC 9728
// WWW-Authenticate challenge metadata when ResourceMetadataURL is set.
func BearerAuth(cfg BearerAuthConfig) Middleware {
	return sdkauth.RequireBearerToken(cfg.Verifier, &sdkauth.RequireBearerTokenOptions{
		ResourceMetadataURL:    cfg.ResourceMetadataURL,
		Scopes:                 cfg.Scopes,
		AllowMissingExpiration: cfg.AllowMissingExpiration,
		ClockSkew:              cfg.ClockSkew,
	})
}

// Config configures Handler and Serve.
type Config struct {
	// Logger receives the server's lifecycle log. Nil means slog.Default().
	Logger *slog.Logger
	// MCP is the handler to serve, for example mcp.NewStreamableHTTPHandler(...).
	MCP http.Handler
	// Auth verifies the caller, typically BearerAuth(...) or auth.RequireBearerToken(...).
	// Nil serves MCP without authentication, which is only right behind
	// something that already authenticates.
	Auth Middleware
	// ReadOnlyMCP is an optional second MCP handler (for example a read-only
	// toolset for chat clients) mounted at ReadOnlyPath.
	ReadOnlyMCP http.Handler
	// ReadOnlyAuth verifies callers on ReadOnlyMCP. Nil falls back to Auth.
	ReadOnlyAuth Middleware
	// ProtectedResource enables RFC 9728 OAuth Protected Resource Metadata
	// discovery on ProtectedResourcePath (unauthenticated, behind Before guards).
	ProtectedResource *oauthex.ProtectedResourceMetadata
	// Name labels the server in the log. Empty means "mcp".
	Name string
	// Addr is the host:port to listen on. Serve needs it; Handler ignores it.
	Addr string
	// Path is where MCP is mounted. Empty means DefaultPath.
	Path string
	// ReadOnlyPath is where ReadOnlyMCP is mounted. Empty means DefaultReadOnlyPath.
	ReadOnlyPath string
	// ProtectedResourcePath overrides the metadata mount path. Empty mounts
	// DefaultProtectedResourcePath and the path-suffixed RFC 9728 URLs for the
	// configured MCP paths.
	ProtectedResourcePath string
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

func wrapChain(h http.Handler, before []Middleware, auth Middleware, after []Middleware) http.Handler {
	for _, wrap := range slices.Backward(after) {
		h = wrap(h)
	}
	if auth != nil {
		h = auth(h)
	}
	for _, wrap := range slices.Backward(before) {
		h = wrap(h)
	}

	return h
}

// Handler is the mux Serve serves: cfg.MCP behind Before, Auth and After on
// cfg.Path (plus optional ReadOnlyMCP and RFC 9728 ProtectedResource metadata),
// and an open probe on cfg.HealthPath.
func Handler(cfg Config) http.Handler {
	path := cfg.Path
	if path == "" {
		path = DefaultPath
	}
	health := cfg.HealthPath
	if health == "" {
		health = DefaultHealthPath
	}

	mux := http.NewServeMux()
	mux.Handle(path, wrapChain(cfg.MCP, cfg.Before, cfg.Auth, cfg.After))

	var roPath string
	if cfg.ReadOnlyMCP != nil {
		roPath = cfg.ReadOnlyPath
		if roPath == "" {
			roPath = DefaultReadOnlyPath
		}
		roAuth := cfg.ReadOnlyAuth
		if roAuth == nil {
			roAuth = cfg.Auth
		}
		mux.Handle(roPath, wrapChain(cfg.ReadOnlyMCP, cfg.Before, roAuth, cfg.After))
	}

	if cfg.ProtectedResource != nil {
		meta := wrapChain(sdkauth.ProtectedResourceMetadataHandler(cfg.ProtectedResource), cfg.Before, nil, nil)
		for _, metaPath := range protectedResourcePaths(cfg.ProtectedResourcePath, path, roPath) {
			mux.Handle(metaPath, meta)
		}
	}

	mux.HandleFunc(health, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	return mux
}

func protectedResourcePaths(override, mcpPath, roPath string) []string {
	if override != "" {
		return []string{override}
	}

	paths := []string{DefaultProtectedResourcePath}
	seen := map[string]struct{}{DefaultProtectedResourcePath: {}}
	for _, p := range []string{mcpPath, roPath} {
		if p == "" || p == "/" {
			continue
		}
		suffixed := DefaultProtectedResourcePath + "/" + strings.TrimLeft(p, "/")
		if _, ok := seen[suffixed]; ok {
			continue
		}
		seen[suffixed] = struct{}{}
		paths = append(paths, suffixed)
	}

	return paths
}

// ResourceMetadataURL returns the RFC 9728 protected-resource metadata URL for
// resource: the origin plus DefaultProtectedResourcePath, with the resource's
// path appended. An unparseable or non-absolute resource returns "".
func ResourceMetadataURL(resource string) string {
	u, err := url.Parse(strings.TrimSpace(resource))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	path := strings.TrimRight(u.Path, "/")
	if path == "" || path == "/" {
		return u.Scheme + "://" + u.Host + DefaultProtectedResourcePath
	}

	return u.Scheme + "://" + u.Host + DefaultProtectedResourcePath + path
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
	if cfg.ProtectedResource != nil && cfg.ProtectedResource.Resource == "" {
		return errors.New("mcphttp: protected resource metadata requires Resource")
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
