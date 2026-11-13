package secureheaders

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// DefaultHSTSMaxAge is one year, in seconds.
const DefaultHSTSMaxAge = 31536000

// Security header names and values, sent on every response.
const (
	secHeaderContentTypeOptions = "X-Content-Type-Options"
	secHeaderFrameOptions       = "X-Frame-Options"
	secHeaderReferrerPolicy     = "Referrer-Policy"
	secHeaderCOOP               = "Cross-Origin-Opener-Policy"
	secHeaderCORP               = "Cross-Origin-Resource-Policy"
	secHeaderPermissionsPolicy  = "Permissions-Policy"
	secHeaderHSTS               = "Strict-Transport-Security"
	secHeaderCacheControl       = "Cache-Control"
	secHeaderCSP                = "Content-Security-Policy"

	secValueNoSniff          = "nosniff"
	secValueFrameDeny        = "DENY"
	secValueSameOrigin       = "same-origin"
	secValuePermissionsAllow = "camera=(), microphone=(), geolocation=()"
	secValueNoStore          = "no-store"
)

// Config tunes SecurityHeaders. The zero value sends the
// baseline headers (nosniff, frame-deny, referrer, COOP/CORP, permissions) with
// no HSTS and no no-store default.
type Config struct {
	FrameOptions          string
	NoStorePrefix         string
	ContentSecurityPolicy string
	NoStorePrefixes       []string
	HSTSMaxAge            int
	HSTS                  bool
}

// New returns middleware that sets the response headers a browser
// needs to treat the app as the only thing on its origin. HSTS is opt-in (see
// SecurityHeadersConfig.HSTS); API responses can default to no-store through
// SecurityHeadersConfig.NoStorePrefix.
func New(cfg Config) gin.HandlerFunc {
	frame := cfg.FrameOptions
	if frame == "" {
		frame = secValueFrameDeny
	}

	hsts := ""
	if cfg.HSTS {
		maxAge := cfg.HSTSMaxAge
		if maxAge <= 0 {
			maxAge = DefaultHSTSMaxAge
		}
		hsts = "max-age=" + strconv.Itoa(maxAge)
	}

	noStore := make([]string, 0, len(cfg.NoStorePrefixes)+1)
	for _, prefix := range append([]string{cfg.NoStorePrefix}, cfg.NoStorePrefixes...) {
		if trimmed := strings.TrimSuffix(prefix, "/"); trimmed != "" {
			noStore = append(noStore, trimmed)
		}
	}

	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set(secHeaderContentTypeOptions, secValueNoSniff)
		h.Set(secHeaderFrameOptions, frame)
		h.Set(secHeaderReferrerPolicy, secValueSameOrigin)
		h.Set(secHeaderCOOP, secValueSameOrigin)
		h.Set(secHeaderCORP, secValueSameOrigin)
		h.Set(secHeaderPermissionsPolicy, secValuePermissionsAllow)
		if hsts != "" {
			h.Set(secHeaderHSTS, hsts)
		}
		if cfg.ContentSecurityPolicy != "" {
			h.Set(secHeaderCSP, cfg.ContentSecurityPolicy)
		}
		if underAny(c.Request.URL.Path, noStore) {
			h.Set(secHeaderCacheControl, secValueNoStore)
		}
		c.Next()
	}
}

// underAny reports whether path is one of the prefixes or inside one.
func underAny(path string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}

	return false
}
