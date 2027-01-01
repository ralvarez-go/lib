package gin

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/http/rest/problem"
)

// LoggerConfig configures Logger. The zero value logs to slog.Default.
type LoggerConfig struct {
	// Logger receives the request records. Nil means slog.Default().
	Logger *slog.Logger
	// UserID returns the authenticated user id for the request, or "" when
	// there is none. It runs after the handler, so it can read values the
	// auth middleware stored. Nil omits the user_id attribute.
	UserID func(*gin.Context) string
	// SkipPaths lists request paths that are not logged, e.g. health checks.
	SkipPaths []string
	// SkipPrefixes lists path prefixes that are not logged, e.g. "/assets/"
	// for an embedded frontend's static files. A prefix of "/" skips everything.
	SkipPrefixes []string
}

// Logger writes one structured record per request after it completes: method,
// path, route, status, latency_ms, client_ip, correlation_id and, when
// configured, user_id. The level follows the status: Info below 400, Warn for
// 4xx, Error for 5xx.
//
// The raw query string is never logged, because it can carry tokens; path is
// the URL path only and route is the matched route pattern.
func Logger(cfg LoggerConfig) gin.HandlerFunc {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		path := c.Request.URL.Path
		if slices.Contains(cfg.SkipPaths, path) ||
			slices.ContainsFunc(cfg.SkipPrefixes, func(prefix string) bool { return strings.HasPrefix(path, prefix) }) {
			return
		}

		status := c.Writer.Status()
		attrs := []any{
			"method", c.Request.Method,
			"path", path,
			"route", c.FullPath(),
			"status", status,
			"latency_ms", time.Since(start).Milliseconds(),
			"client_ip", c.ClientIP(),
			problem.CorrelationIDKey, CorrelationID(c),
		}
		if cfg.UserID != nil {
			if id := cfg.UserID(c); id != "" {
				attrs = append(attrs, "user_id", id)
			}
		}

		level := slog.LevelInfo
		switch {
		case status >= http.StatusInternalServerError:
			level = slog.LevelError
		case status >= http.StatusBadRequest:
			level = slog.LevelWarn
		}
		logger.Log(c.Request.Context(), level, "request", attrs...)
	}
}
