package wailskit

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
)

var assets = fstest.MapFS{
	"index.html":    {Data: []byte("<html>app</html>")},
	"assets/app.js": {Data: []byte("console.log(1)")},
}

func get(t *testing.T, h http.Handler, target string) (code int, body string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody))
	data, _ := io.ReadAll(rec.Body)

	return rec.Code, string(data)
}

func TestSPA(t *testing.T) {
	t.Parallel()
	h := SPA(assets)
	tests := []struct {
		target   string
		contains string
		code     int
	}{
		{"/", "app</html>", 200},
		{"/index.html", "app</html>", 200},
		{"/assets/app.js", "console.log", 200},
		{"/investments/42", "app</html>", 200},
		{"/assets/stale.js", "", 404},
		{"/assets", "app</html>", 200},
	}
	for _, tt := range tests {
		code, body := get(t, h, tt.target)
		if code != tt.code || !strings.Contains(body, tt.contains) {
			t.Errorf("%s: got %d %q, want %d containing %q", tt.target, code, body, tt.code, tt.contains)
		}
	}
}

func TestHandlerRoutesTheAPIAndTheApp(t *testing.T) {
	t.Parallel()
	srv, _ := newAPI(t)
	h, proxy, err := Handler(Config{
		Assets: assets,
		API:    ProxyConfig{Target: mustURL(t, srv.URL)},
		Routes: []string{"/v1/", "GET /health"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if proxy == nil {
		t.Fatal("no proxy returned")
	}

	if _, body := get(t, h, "/dashboard"); !strings.Contains(body, "app") {
		t.Errorf("/dashboard served %q, want the app", body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/auth/login", http.NoBody))
	if proxy.Jar().Len() != 2 {
		t.Errorf("/v1/ did not reach the API, jar holds %d cookies", proxy.Jar().Len())
	}
}

func TestHandlerValidatesItsConfig(t *testing.T) {
	t.Parallel()
	api := ProxyConfig{Target: mustURL(t, "http://x")}
	tests := map[string]Config{
		"no assets": {API: api, Routes: []string{"/v1/"}},
		"no routes": {Assets: assets, API: api},
		"no target": {Assets: assets, Routes: []string{"/v1/"}},
	}
	for name, cfg := range tests {
		if _, _, err := Handler(cfg); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	return u
}
