package nethttp_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.ralva.dev/lib/http/nethttp"
)

func serve(
	t *testing.T, cfg nethttp.SecureHeadersConfig, path string, inner http.HandlerFunc,
) *httptest.ResponseRecorder {
	t.Helper()
	if inner == nil {
		inner = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
	rec := httptest.NewRecorder()
	nethttp.SecureHeaders(cfg)(inner).ServeHTTP(rec, req)

	return rec
}

func TestSecureHeadersZeroValueSendsTheBaseline(t *testing.T) {
	t.Parallel()

	h := serve(t, nethttp.SecureHeadersConfig{}, "/", nil).Header()

	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "no-referrer",
	} {
		if got := h.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if got := h.Get("Content-Security-Policy"); got != "" {
		t.Errorf("Content-Security-Policy = %q, want it omitted by default", got)
	}
	if got := h.Get("Cache-Control"); got != "" {
		t.Errorf("Cache-Control = %q, want none without a prefix", got)
	}
}

func TestSecureHeadersSendsTheConfiguredPolicyAndOverrides(t *testing.T) {
	t.Parallel()

	h := serve(t, nethttp.SecureHeadersConfig{
		FrameOptions: "SAMEORIGIN", ReferrerPolicy: "same-origin", ContentSecurityPolicy: nethttp.SinglePageAppCSP,
	}, "/", nil).Header()

	if got := h.Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("X-Frame-Options = %q, want SAMEORIGIN", got)
	}
	if got := h.Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy = %q, want same-origin", got)
	}
	if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("Content-Security-Policy = %q, want frame-ancestors 'none'", csp)
	}
}

func TestSecureHeadersNoStoreFollowsPathSegments(t *testing.T) {
	t.Parallel()

	cfg := nethttp.SecureHeadersConfig{NoStorePrefixes: []string{"/admin/v1", "/oauth/"}}

	for path, want := range map[string]string{
		"/admin/v1":         "no-store",
		"/admin/v1/me":      "no-store",
		"/oauth/token":      "no-store",
		"/oauth":            "no-store",
		"/admin/v10/other":  "",
		"/assets/app.js":    "",
		"/.well-known/jwks": "",
	} {
		if got := serve(t, cfg, path, nil).Header().Get("Cache-Control"); got != want {
			t.Errorf("%s Cache-Control = %q, want %q", path, got, want)
		}
	}
}

func TestSecureHeadersLetTheHandlerOverrideCaching(t *testing.T) {
	t.Parallel()

	cfg := nethttp.SecureHeadersConfig{NoStorePrefixes: []string{"/v1"}}

	rec := serve(t, cfg, "/v1/x", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "private, max-age=60")
	})

	if got := rec.Header().Get("Cache-Control"); got != "private, max-age=60" {
		t.Errorf("Cache-Control = %q, want the handler's own", got)
	}
}
