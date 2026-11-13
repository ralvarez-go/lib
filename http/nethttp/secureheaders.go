package nethttp

import (
	"net/http"
	"strings"
)

// Security response header names and the values SecureHeaders sets.
const (
	headerContentTypeOptions    = "X-Content-Type-Options"
	headerFrameOptions          = "X-Frame-Options"
	headerReferrerPolicy        = "Referrer-Policy"
	headerContentSecurityPolicy = "Content-Security-Policy"
	headerCacheControl          = "Cache-Control"

	valueNoSniff         = "nosniff"
	valueFrameDeny       = "DENY"
	valueReferrerNone    = "no-referrer"
	valueCacheNoStore    = "no-store"
	pathSegmentSeparator = "/"
)

// SinglePageAppCSP confines a single-page app to its own origin: no inline
// scripts, no framing, no plugins, no foreign form targets. Styles may be
// inline because chart libraries set them. Pass it as
// SecureHeadersConfig.ContentSecurityPolicy for an embedded app.
const SinglePageAppCSP = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"

// SecureHeadersConfig tunes SecureHeaders. The zero value sends nosniff, frame
// denial and a no-referrer policy.
type SecureHeadersConfig struct {
	// FrameOptions sets X-Frame-Options. Empty means "DENY".
	FrameOptions string
	// ReferrerPolicy sets Referrer-Policy. Empty means "no-referrer".
	ReferrerPolicy string
	// ContentSecurityPolicy sets Content-Security-Policy. Empty omits the header;
	// SinglePageAppCSP suits an embedded app.
	ContentSecurityPolicy string
	// NoStorePrefixes makes responses whose path is a prefix itself, or starts
	// with "prefix/", carry Cache-Control: no-store, so tokens and one-time
	// secrets never land in a shared or disk cache. A handler that sets its own
	// Cache-Control overrides it, because SecureHeaders runs first.
	NoStorePrefixes []string
}

// SecureHeaders returns middleware that sets the headers a browser needs to
// treat the app as the only thing on its origin, and keeps the paths in
// cfg.NoStorePrefixes out of caches.
func SecureHeaders(cfg SecureHeadersConfig) func(http.Handler) http.Handler {
	frame := cfg.FrameOptions
	if frame == "" {
		frame = valueFrameDeny
	}
	referrer := cfg.ReferrerPolicy
	if referrer == "" {
		referrer = valueReferrerNone
	}
	noStore := make([]string, 0, len(cfg.NoStorePrefixes))
	for _, prefix := range cfg.NoStorePrefixes {
		noStore = append(noStore, strings.TrimSuffix(prefix, pathSegmentSeparator))
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set(headerContentTypeOptions, valueNoSniff)
			h.Set(headerFrameOptions, frame)
			h.Set(headerReferrerPolicy, referrer)
			if cfg.ContentSecurityPolicy != "" {
				h.Set(headerContentSecurityPolicy, cfg.ContentSecurityPolicy)
			}
			if underAny(r.URL.Path, noStore) {
				h.Set(headerCacheControl, valueCacheNoStore)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// underAny reports whether path is one of the prefixes or inside one.
func underAny(path string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if path == prefix || strings.HasPrefix(path, prefix+pathSegmentSeparator) {
			return true
		}
	}

	return false
}
