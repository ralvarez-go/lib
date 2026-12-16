package mcphttp

import (
	"fmt"
	"log/slog"
	"net/http"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"

	"go.ralva.dev/lib/mcpserver/httpguard"
	"go.ralva.dev/lib/ratelimit"
	ratelimitmem "go.ralva.dev/lib/ratelimit/memory"
)

const (
	// DefaultIPRatePerMinute is the per-client-address request rate charged
	// before authentication: twice the per-caller rate, so two callers behind
	// one address do not trip it while a flood of invalid tokens stays bounded.
	DefaultIPRatePerMinute = 240
	// DefaultIPRateBurst is the per-address burst charged before authentication.
	DefaultIPRateBurst = 60
	// DefaultCallerRatePerMinute is the per-caller steady request rate after
	// authentication.
	DefaultCallerRatePerMinute = 120
	// DefaultCallerRateBurst is the per-caller burst after authentication.
	DefaultCallerRateBurst = 30
)

// EdgeConfig configures the standard streamable-HTTP edge shared by the
// personal MCP servers: the Host allow-list, the browser cross-origin check,
// the per-address rate limit, and optionally the per-caller rate limit after
// authentication.
type EdgeConfig struct {
	// Logger receives rate-limit failures. Nil means slog.Default().
	Logger *slog.Logger
	// AllowedHosts is the Host allow-list, without ports. Empty allows any.
	AllowedHosts []string
	// TrustedPlatform names the header the hosting platform sets with the real
	// client IP (for example CF-Connecting-IP behind Cloudflare Tunnel).
	TrustedPlatform string
	// IPRatePerMinute and IPRateBurst configure the per-address limiter. Zero
	// means DefaultIPRatePerMinute / DefaultIPRateBurst.
	IPRatePerMinute int
	IPRateBurst     int
	// PerCaller enables the per-caller limit after authentication. Its zero
	// rate/burst fields mean DefaultCallerRatePerMinute / DefaultCallerRateBurst.
	PerCaller           bool
	CallerRatePerMinute int
	CallerRateBurst     int
	// IPLimiter and CallerLimiter override the built memory limiters, for tests
	// or a shared limiter. Nil builds one from the rate fields.
	IPLimiter     ratelimit.Limiter
	CallerLimiter ratelimit.Limiter
}

// ApplyEdge adds the standard edge guards to cfg: the before-auth guards are
// appended to cfg.Before and, when PerCaller is true, the per-caller limiter is
// appended to cfg.After. Existing middleware in cfg is preserved.
func ApplyEdge(cfg Config, edge EdgeConfig) (Config, error) {
	logger := edge.Logger
	if logger == nil {
		logger = slog.Default()
	}
	ipLimiter := edge.IPLimiter
	if ipLimiter == nil {
		var err error
		ipLimiter, err = ratelimitmem.New(httpguard.PerMinute{
			Rate: edge.IPRatePerMinute, Burst: edge.IPRateBurst,
		}.Config(DefaultIPRatePerMinute, DefaultIPRateBurst))
		if err != nil {
			return Config{}, fmt.Errorf("mcphttp: ip rate limiter: %w", err)
		}
	}
	cfg.Before = append(cfg.Before,
		httpguard.HostGuard(edge.AllowedHosts),
		http.NewCrossOriginProtection().Handler,
		httpguard.RateLimit(httpguard.LimitConfig{
			Limiter: ipLimiter,
			Key:     httpguard.IPKey(edge.TrustedPlatform),
			Logger:  logger,
		}),
	)
	if edge.PerCaller {
		limiter := edge.CallerLimiter
		if limiter == nil {
			var err error
			limiter, err = ratelimitmem.New(httpguard.PerMinute{
				Rate: edge.CallerRatePerMinute, Burst: edge.CallerRateBurst,
			}.Config(DefaultCallerRatePerMinute, DefaultCallerRateBurst))
			if err != nil {
				return Config{}, fmt.Errorf("mcphttp: caller rate limiter: %w", err)
			}
		}
		cfg.After = append(cfg.After, httpguard.RateLimit(httpguard.LimitConfig{
			Limiter: limiter,
			Key:     VerifiedUser,
			Logger:  logger,
		}))
	}

	return cfg, nil
}

// VerifiedUser keys a per-caller limiter by the user the bearer token verified
// as; a request without a verified non-empty user is refused.
func VerifiedUser(r *http.Request) (string, bool) {
	info := sdkauth.TokenInfoFromContext(r.Context())
	if info == nil || info.UserID == "" {
		return "", false
	}

	return info.UserID, true
}
