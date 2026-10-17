package secureheaders_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ralvarezdev/ginkit/secureheaders"

	"github.com/gin-gonic/gin"
)

func securityRouter(cfg secureheaders.Config) *gin.Engine {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(secureheaders.New(cfg))
	r.GET("/v1/profiles", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	r.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	return r
}

func securityProbe(r *gin.Engine, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, http.NoBody))

	return rec
}

func TestSecurityHeadersBaseline(t *testing.T) {
	t.Parallel()

	h := securityProbe(securityRouter(secureheaders.Config{}), "/v1/profiles").Header()

	for header, want := range map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              "same-origin",
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
	} {
		if got := h.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if got := h.Get("Strict-Transport-Security"); got != "" {
		t.Errorf("HSTS = %q, want empty by default", got)
	}
	if got := h.Get("Cache-Control"); got != "" {
		t.Errorf("Cache-Control = %q, want empty by default", got)
	}
}

func TestSecurityHeadersHSTSAndNoStore(t *testing.T) {
	t.Parallel()

	r := securityRouter(secureheaders.Config{HSTS: true, NoStorePrefix: "/v1"})

	if got := securityProbe(r, "/v1/profiles").Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("HSTS = %q, want max-age=31536000", got)
	}
	if got := securityProbe(r, "/v1/profiles").Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("API Cache-Control = %q, want no-store", got)
	}
	if got := securityProbe(r, "/health").Header().Get("Cache-Control"); got != "" {
		t.Errorf("non-API Cache-Control = %q, want empty", got)
	}
}

func TestSecurityHeadersHSTSMaxAgeOverride(t *testing.T) {
	t.Parallel()

	r := securityRouter(secureheaders.Config{HSTS: true, HSTSMaxAge: 60})
	if got := securityProbe(r, "/health").Header().Get("Strict-Transport-Security"); got != "max-age=60" {
		t.Errorf("HSTS = %q, want max-age=60", got)
	}
}

func TestSecurityHeadersNoStoreCoversEveryConfiguredPrefix(t *testing.T) {
	t.Parallel()

	r := securityRouter(secureheaders.Config{NoStorePrefix: "/v1", NoStorePrefixes: []string{"/admin/v1", "/health/"}})

	for path, want := range map[string]string{
		"/v1/profiles": "no-store",
		"/health":      "no-store",
		"/other":       "",
	} {
		if got := securityProbe(r, path).Header().Get("Cache-Control"); got != want {
			t.Errorf("%s Cache-Control = %q, want %q", path, got, want)
		}
	}
}

func TestSecurityHeadersSendsAContentSecurityPolicyOnlyWhenAsked(t *testing.T) {
	t.Parallel()

	if got := securityProbe(
		securityRouter(secureheaders.Config{}),
		"/health",
	).Header().
		Get("Content-Security-Policy"); got != "" {
		t.Errorf("Content-Security-Policy = %q, want empty by default", got)
	}
	r := securityRouter(secureheaders.Config{ContentSecurityPolicy: "default-src 'self'"})
	if got := securityProbe(r, "/health").Header().Get("Content-Security-Policy"); got != "default-src 'self'" {
		t.Errorf("Content-Security-Policy = %q, want default-src 'self'", got)
	}
}
