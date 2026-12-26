package cors_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.ralva.dev/lib/http/gin/cors"

	"github.com/gin-gonic/gin"

	ginlib "go.ralva.dev/lib/http/gin"
)

const appOrigin = "https://app.example.com"

func newCORSRouter(t *testing.T, cfg cors.Config) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mw, err := cors.New(cfg)
	if err != nil {
		t.Fatalf("CORS: %v", err)
	}
	r := gin.New()
	r.Use(mw)
	r.GET("/x", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	r.POST("/x", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	return r
}

func doCORS(t *testing.T, r *gin.Engine, method, origin string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, "http://api.example.com/x", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	return w
}

func hasVaryOrigin(w *httptest.ResponseRecorder) bool {
	for _, v := range w.Header().Values("Vary") {
		for part := range strings.SplitSeq(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "Origin") {
				return true
			}
		}
	}

	return false
}

func TestCORS_allowedOriginGetsHeadersAndVary(t *testing.T) {
	t.Parallel()
	r := newCORSRouter(t, cors.Config{AllowOrigins: []string{appOrigin}, AllowCredentials: true})

	w := doCORS(t, r, http.MethodGet, appOrigin, nil)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != appOrigin {
		t.Errorf("Allow-Origin = %q, want %q", got, appOrigin)
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Error("Allow-Credentials missing")
	}
	if !hasVaryOrigin(w) {
		t.Errorf("Vary = %v, want Origin", w.Header().Values("Vary"))
	}
	expose := w.Header().Get("Access-Control-Expose-Headers")
	for _, h := range []string{"X-Request-Id", "Retry-After", "Idempotency-Replayed"} {
		if !strings.Contains(expose, h) {
			t.Errorf("Expose-Headers %q lacks %s", expose, h)
		}
	}
}

func TestCORS_preflight(t *testing.T) {
	t.Parallel()
	r := newCORSRouter(t, cors.Config{AllowOrigins: []string{appOrigin}, MaxAge: time.Hour})

	w := doCORS(t, r, http.MethodOptions, appOrigin, map[string]string{
		"Access-Control-Request-Method":  "POST",
		"Access-Control-Request-Headers": "Idempotency-Key",
	})

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", w.Code)
	}
	if !strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Errorf("Allow-Methods = %q", w.Header().Get("Access-Control-Allow-Methods"))
	}
	if !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
		t.Errorf("Allow-Headers = %q lacks Idempotency-Key", w.Header().Get("Access-Control-Allow-Headers"))
	}
	if got := w.Header().Get("Access-Control-Max-Age"); got != "3600" {
		t.Errorf("Max-Age = %q, want 3600", got)
	}
	if !hasVaryOrigin(w) {
		t.Errorf("preflight Vary = %v, want Origin", w.Header().Values("Vary"))
	}
}

func TestCORS_disallowedOriginIs403WithVary(t *testing.T) {
	t.Parallel()
	r := newCORSRouter(t, cors.Config{AllowOrigins: []string{appOrigin}, AllowCredentials: true})

	w := doCORS(t, r, http.MethodGet, "https://evil.example.com", nil)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("a disallowed origin was echoed")
	}
	if !hasVaryOrigin(w) {
		t.Error("the 403 lacks Vary: Origin, so a cache could serve it to every origin")
	}
}

func TestCORS_requestWithoutOriginPassesWithVary(t *testing.T) {
	t.Parallel()
	r := newCORSRouter(t, cors.Config{AllowOrigins: []string{appOrigin}})

	w := doCORS(t, r, http.MethodGet, "", nil)

	if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("status=%d ACAO=%q, want 200 and none", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	if !hasVaryOrigin(w) {
		t.Error("no-Origin response lacks Vary: Origin")
	}
}

func TestCORS_originsAreNormalised(t *testing.T) {
	t.Parallel()
	r := newCORSRouter(t, cors.Config{AllowOrigins: []string{"  HTTPS://App.Example.com/ ", "", appOrigin}})

	if got := doCORS(
		t,
		r,
		http.MethodGet,
		appOrigin,
		nil,
	).Header().
		Get("Access-Control-Allow-Origin"); got != appOrigin {
		t.Fatalf("Allow-Origin = %q, want %q", got, appOrigin)
	}
}

func TestCORS_customHeadersReplaceTheDefaults(t *testing.T) {
	t.Parallel()
	r := newCORSRouter(t, cors.Config{
		AllowOrigins:  []string{appOrigin},
		AllowMethods:  []string{http.MethodGet},
		AllowHeaders:  []string{"X-Custom"},
		ExposeHeaders: []string{"X-Next-Cursor"},
	})

	pre := doCORS(t, r, http.MethodOptions, appOrigin, map[string]string{"Access-Control-Request-Method": "GET"})
	if got := pre.Header().Get("Access-Control-Allow-Headers"); got != "X-Custom" {
		t.Errorf("Allow-Headers = %q, want X-Custom only", got)
	}
	if got := pre.Header().Get("Access-Control-Allow-Methods"); got != "GET" {
		t.Errorf("Allow-Methods = %q, want GET only", got)
	}
	if got := doCORS(
		t,
		r,
		http.MethodGet,
		appOrigin,
		nil,
	).Header().
		Get("Access-Control-Expose-Headers"); got != "X-Next-Cursor" {
		t.Errorf("Expose-Headers = %q, want X-Next-Cursor only", got)
	}
}

func TestCORS_wildcardWithoutCredentials(t *testing.T) {
	t.Parallel()
	r := newCORSRouter(t, cors.Config{AllowOrigins: []string{"*"}})

	w := doCORS(t, r, http.MethodGet, "https://anything.example.org", nil)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("Allow-Origin = %q, want *", got)
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Error("credentials were allowed with a wildcard origin")
	}
	pre := doCORS(t, r, http.MethodOptions, "https://anything.example.org", map[string]string{
		"Access-Control-Request-Method":  "POST",
		"Access-Control-Request-Headers": "Content-Type",
	})
	if strings.Contains(strings.ToLower(pre.Header().Get("Access-Control-Allow-Headers")), "authorization") {
		t.Errorf(
			"wildcard default Allow-Headers must omit Authorization, got %q",
			pre.Header().Get("Access-Control-Allow-Headers"),
		)
	}
}

func TestCORS_refusesUnsafeOrMalformedConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  cors.Config
	}{
		{"no origins is not allow-all", cors.Config{}},
		{"only blanks", cors.Config{AllowOrigins: []string{" ", ""}}},
		{"wildcard with credentials", cors.Config{AllowOrigins: []string{"*"}, AllowCredentials: true}},
		{
			"wildcard with Authorization header",
			cors.Config{AllowOrigins: []string{"*"}, AllowHeaders: []string{"Authorization"}},
		},
		{
			"wildcard with lowercase authorization",
			cors.Config{AllowOrigins: []string{"*"}, AllowHeaders: []string{" authorization "}},
		},
		{"wildcard mixed with origins", cors.Config{AllowOrigins: []string{"*", appOrigin}}},
		{"subdomain wildcard", cors.Config{AllowOrigins: []string{"https://*.example.com"}}},
		{"no scheme", cors.Config{AllowOrigins: []string{"app.example.com"}}},
		{"unsupported scheme", cors.Config{AllowOrigins: []string{"ftp://app.example.com"}}},
		{"path", cors.Config{AllowOrigins: []string{"https://app.example.com/app"}}},
		{"userinfo", cors.Config{AllowOrigins: []string{"https://user@app.example.com"}}},
	}
	for _, tc := range tests {
		if _, err := cors.New(tc.cfg); !errors.Is(err, cors.ErrConfig) {
			t.Errorf("%s: err = %v, want ErrCORSConfig", tc.name, err)
		}
	}
}

func newRequireOriginRouter(t *testing.T, origins []string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mw, err := cors.RequireOrigin(origins)
	if err != nil {
		t.Fatalf("RequireOrigin: %v", err)
	}
	r := gin.New()
	r.Use(ginlib.RequestID(), mw)
	r.POST("/x", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	return r
}

func TestRequireOrigin(t *testing.T) {
	t.Parallel()
	r := newRequireOriginRouter(t, []string{appOrigin})

	tests := []struct {
		name, origin string
		want         int
	}{
		{"listed origin", appOrigin, http.StatusOK},
		{"case-insensitive", "HTTPS://APP.EXAMPLE.COM", http.StatusOK},
		{"foreign origin", "https://evil.example.com", http.StatusForbidden},
		{"missing origin", "", http.StatusForbidden},
	}
	for _, tc := range tests {
		w := doCORS(t, r, http.MethodPost, tc.origin, nil)
		if w.Code != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, w.Code, tc.want)
		}
		if !hasVaryOrigin(w) {
			t.Errorf("%s: Vary lacks Origin", tc.name)
		}
	}
}

func TestRequireOrigin_rejectionIsAProblem(t *testing.T) {
	t.Parallel()
	w := doCORS(t, newRequireOriginRouter(t, []string{appOrigin}), http.MethodPost, "", nil)

	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Errorf("Content-Type = %q, want problem+json", ct)
	}
	if !strings.Contains(w.Body.String(), `"status":403`) {
		t.Errorf("body = %s", w.Body.String())
	}
}

func TestRequireOrigin_refusesWildcardAndEmpty(t *testing.T) {
	t.Parallel()

	for _, origins := range [][]string{nil, {"*"}, {"not-an-origin"}} {
		if _, err := cors.RequireOrigin(origins); !errors.Is(err, cors.ErrConfig) {
			t.Errorf("RequireOrigin(%v) err = %v, want ErrCORSConfig", origins, err)
		}
	}
}
