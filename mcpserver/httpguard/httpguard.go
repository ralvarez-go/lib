// Package httpguard holds the HTTP middleware an MCP endpoint needs in front of
// its handler and the SDK does not provide: a Host allow-list, a client
// address that can be trusted behind a platform proxy, and rate limits keyed by
// that address or by the verified caller.
//
// The guards are plain net/http middleware, so they compose in any order. The
// usual one, outermost first, is HostGuard, the SDK's cross-origin protection,
// a RateLimit keyed by IPKey, the bearer authentication and a RateLimit keyed
// by the verified user. The first three cost nothing and run before the
// backend is asked anything, so a rebinding Host or a flood of invalid tokens
// never reaches it.
package httpguard

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ralvarezdev/ratelimit"
)

// headerRetryAfter tells a throttled client when to retry.
const headerRetryAfter = "Retry-After"

// KeyFunc names the bucket a request is charged to. ok false means the request
// has no identity to charge, and RateLimit answers 401.
type KeyFunc func(r *http.Request) (key string, ok bool)

// LimitConfig configures RateLimit.
type LimitConfig struct {
	// Limiter holds the buckets. Nil makes RateLimit a no-op.
	Limiter ratelimit.Limiter
	// Key names the bucket of a request. Nil means IPKey("").
	Key KeyFunc
	// Logger receives a limiter failure. Nil means slog.Default().
	Logger *slog.Logger
}

// PerMinute is a token-bucket configuration in the units an operator writes: a
// steady rate per minute and a burst. A zero field takes the default given to
// Config.
type PerMinute struct {
	Rate  int
	Burst int
}

// ClientIP is the address r came from. When platformHeader names a header the
// hosting platform sets with the real client IP (CF-Connecting-IP behind
// Cloudflare Tunnel) and the request carries a valid IP in it, that is the
// answer; otherwise it is the TCP peer.
//
// Trust platformHeader only while the server is reachable exclusively through
// that platform: anyone who can reach it directly can set the header to
// anything. A request without the header (a local caller, a health probe) falls
// back to its peer on purpose, so it gets its own bucket.
func ClientIP(r *http.Request, platformHeader string) string {
	if platformHeader != "" {
		if v := strings.TrimSpace(r.Header.Get(platformHeader)); net.ParseIP(v) != nil {
			return v
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}

// HostGuard answers 421 Misdirected Request for a request whose Host is not in
// allowed. Ports are ignored and the comparison is case-insensitive. A browser
// that a DNS-rebinding attack points at the server still sends the attacker's
// name, and a misrouted proxy request is refused instead of being served.
//
// An empty list allows any Host: the guard is opt-in. Exempt a path (a
// container health probe has no allowed Host) by mounting it outside the guard.
func HostGuard(allowed []string) func(http.Handler) http.Handler {
	if len(allowed) == 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	set := make(map[string]struct{}, len(allowed))
	for _, h := range allowed {
		set[strings.ToLower(strings.TrimSpace(h))] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			if _, ok := set[strings.ToLower(host)]; !ok {
				http.Error(w, "host not allowed", http.StatusMisdirectedRequest)

				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// IPKey charges a request to its ClientIP(r, platformHeader).
func IPKey(platformHeader string) KeyFunc {
	return func(r *http.Request) (string, bool) { return ClientIP(r, platformHeader), true }
}

// RateLimit answers 429 with Retry-After once a request's bucket is empty.
//
// A limiter that fails lets the request through, and says so in the log: the
// limit is a guard against runaway clients and floods, not an access control.
func RateLimit(cfg LimitConfig) func(http.Handler) http.Handler {
	if cfg.Limiter == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	key := cfg.Key
	if key == nil {
		key = IPKey("")
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	limiter := ratelimit.FailOpen(cfg.Limiter, func(ctx context.Context, _ string, err error) {
		logger.WarnContext(ctx, "rate limiter failed, letting the request through", "err", err)
	})

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			k, ok := key(r)
			if !ok {
				http.Error(w, "unauthorized", http.StatusUnauthorized)

				return
			}
			result, _ := limiter.Allow(r.Context(), k) // FailOpen never returns an error
			if !result.Allowed {
				// Round up so a client that honors the header never retries too early.
				seconds := max(1, int((result.RetryAfter+time.Second-1)/time.Second))
				w.Header().Set(headerRetryAfter, strconv.Itoa(seconds))
				http.Error(w, "too many requests", http.StatusTooManyRequests)

				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Config is the ratelimit.Config for p, with defaults filled in for zero
// fields.
func (p PerMinute) Config(defaultRate, defaultBurst int) ratelimit.Config {
	rate, burst := p.Rate, p.Burst
	if rate <= 0 {
		rate = defaultRate
	}
	if burst <= 0 {
		burst = defaultBurst
	}

	return ratelimit.Config{Rate: float64(rate) / time.Minute.Seconds(), Burst: burst}
}
