package ginkit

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

	secValueNoSniff          = "nosniff"
	secValueFrameDeny        = "DENY"
	secValueSameOrigin       = "same-origin"
	secValuePermissionsAllow = "camera=(), microphone=(), geolocation=()"
	secValueNoStore          = "no-store"
)

// SecurityHeadersConfig tunes SecurityHeaders. The zero value sends the
// baseline headers (nosniff, frame-deny, referrer, COOP/CORP, permissions) with
// no HSTS and no no-store default.
type SecurityHeadersConfig struct {
	// FrameOptions sets X-Frame-Options. Empty means "DENY".
	FrameOptions string

	// NoStorePrefix makes responses whose path is the prefix itself or starts
	// with "prefix/" carry Cache-Control: no-store, so user data never lands in
	// a shared or disk cache. Empty disables it. Pass the API group, for example
	// "/v1". A handler that sets its own Cache-Control (for an ETag) overrides
	// it, because this middleware runs before the handler.
	NoStorePrefix string

	// HSTSMaxAge is the Strict-Transport-Security max-age in seconds. Zero or
	// negative means DefaultHSTSMaxAge. includeSubDomains and preload are never
	// sent.
	HSTSMaxAge int

	// HSTS sends Strict-Transport-Security. Enable it only where the origin is
	// served over HTTPS (a TLS-terminating proxy counts): a browser that caches
	// the header from an HTTP origin locks itself out of it.
	HSTS bool
}

// SecurityHeaders returns middleware that sets the response headers a browser
// needs to treat the app as the only thing on its origin. HSTS is opt-in (see
// SecurityHeadersConfig.HSTS); API responses can default to no-store through
// SecurityHeadersConfig.NoStorePrefix.
func SecurityHeaders(cfg SecurityHeadersConfig) gin.HandlerFunc {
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

	noStore := strings.TrimSuffix(cfg.NoStorePrefix, "/")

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
		if noStore != "" {
			if p := c.Request.URL.Path; p == noStore || strings.HasPrefix(p, noStore+"/") {
				h.Set(secHeaderCacheControl, secValueNoStore)
			}
		}
		c.Next()
	}
}
