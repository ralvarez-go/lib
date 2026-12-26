package staticui_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"go.ralva.dev/lib/http/rest/staticui"
)

// build is a small SPA build: the shell, a hashed asset and a stable file.
func build() fstest.MapFS {
	return fstest.MapFS{
		"index.html":        {Data: []byte("<html>shell</html>")},
		"assets/app-abc.js": {Data: []byte("console.log(1)")},
		"favicon.ico":       {Data: []byte("ico")},
	}
}

// serve builds the handler and runs one request.
func serve(t *testing.T, opts staticui.Options, method, target string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := staticui.New(build(), opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	request := httptest.NewRequestWithContext(t.Context(), method, target, http.NoBody)
	for key, values := range header {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestServesTheShellAtTheRoot(t *testing.T) {
	t.Parallel()
	got := serve(t, staticui.Options{}, http.MethodGet, "/", nil)
	if got.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", got.Code)
	}
	if body := got.Body.String(); body != "<html>shell</html>" {
		t.Errorf("body = %q", body)
	}
	if cache := got.Header().Get("Cache-Control"); cache != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cache)
	}
	if got.Header().Get("ETag") == "" {
		t.Error("ETag is empty")
	}
}

func TestClientRoutesFallBackToTheShell(t *testing.T) {
	t.Parallel()
	got := serve(t, staticui.Options{}, http.MethodGet, "/reports/2026", nil)
	if got.Code != http.StatusOK || got.Body.String() != "<html>shell</html>" {
		t.Fatalf("status = %d body = %q", got.Code, got.Body.String())
	}
}

func TestMissingAssetIsNotFound(t *testing.T) {
	t.Parallel()
	got := serve(t, staticui.Options{}, http.MethodGet, "/missing.js", nil)
	if got.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", got.Code)
	}
	if ct := got.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestHashedAssetsAreImmutable(t *testing.T) {
	t.Parallel()
	got := serve(t, staticui.Options{}, http.MethodGet, "/assets/app-abc.js", nil)
	if cache := got.Header().Get("Cache-Control"); !strings.Contains(cache, "immutable") {
		t.Errorf("Cache-Control = %q, want immutable", cache)
	}
	if ct := got.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestStableFileIsRevalidated(t *testing.T) {
	t.Parallel()
	got := serve(t, staticui.Options{}, http.MethodGet, "/favicon.ico", nil)
	if cache := got.Header().Get("Cache-Control"); cache != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cache)
	}
}

func TestEdgeCacheHeaderIsOptIn(t *testing.T) {
	t.Parallel()
	plain := serve(t, staticui.Options{}, http.MethodGet, "/favicon.ico", nil)
	if got := plain.Header().Get("Cloudflare-CDN-Cache-Control"); got != "" {
		t.Errorf("edge header = %q without EdgeCache", got)
	}
	edge := serve(t, staticui.Options{EdgeCache: true}, http.MethodGet, "/favicon.ico", nil)
	if got := edge.Header().Get("Cloudflare-CDN-Cache-Control"); got != "no-store" {
		t.Errorf("edge header = %q, want no-store", got)
	}
}

func TestAPIPrefixNeverFallsBackToTheShell(t *testing.T) {
	t.Parallel()
	got := serve(t, staticui.Options{APIPrefix: "/v1"}, http.MethodGet, "/v1/loans/42", nil)
	if got.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", got.Code)
	}
	clientRoute := serve(t, staticui.Options{APIPrefix: "/v1"}, http.MethodGet, "/reports/42", nil)
	if clientRoute.Code != http.StatusOK {
		t.Fatalf("a client route under another prefix = %d, want 200", clientRoute.Code)
	}
}

func TestConditionalRequest(t *testing.T) {
	t.Parallel()
	first := serve(t, staticui.Options{}, http.MethodGet, "/index.html", nil)
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	second := serve(t, staticui.Options{}, http.MethodGet, "/index.html", http.Header{"If-None-Match": {etag}})
	if second.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want 304", second.Code)
	}
	if second.Body.Len() != 0 {
		t.Errorf("304 carried a body of %d bytes", second.Body.Len())
	}
}

func TestHeadHasHeadersAndNoBody(t *testing.T) {
	t.Parallel()
	got := serve(t, staticui.Options{}, http.MethodHead, "/index.html", nil)
	if got.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", got.Code)
	}
	if got.Body.Len() != 0 {
		t.Errorf("HEAD carried a body of %d bytes", got.Body.Len())
	}
	if got.Header().Get("Content-Length") == "" {
		t.Error("Content-Length is missing")
	}
}

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()
	opts := staticui.Options{ContentSecurityPolicy: "default-src 'self'"}
	got := serve(t, opts, http.MethodGet, "/", nil)
	if csp := got.Header().Get("Content-Security-Policy"); csp != "default-src 'self'" {
		t.Errorf("CSP = %q", csp)
	}
	if got.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("nosniff is missing")
	}
}

func TestSessionCookieIsWrittenOnTheShellOnly(t *testing.T) {
	t.Parallel()
	opts := staticui.Options{Session: &http.Cookie{
		Name: "session", Value: "x", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}}
	shell := serve(t, opts, http.MethodGet, "/", nil)
	if cookie := shell.Header().Get("Set-Cookie"); !strings.HasPrefix(cookie, "session=x") {
		t.Errorf("shell Set-Cookie = %q", cookie)
	}
	asset := serve(t, opts, http.MethodGet, "/assets/app-abc.js", nil)
	if cookie := asset.Header().Get("Set-Cookie"); cookie != "" {
		t.Errorf("asset Set-Cookie = %q, want none", cookie)
	}
}

func TestGzipWhenCompressedAndAccepted(t *testing.T) {
	t.Parallel()
	opts := staticui.Options{Compress: true}
	plain := serve(t, opts, http.MethodGet, "/index.html", nil)
	if got := plain.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("Content-Encoding = %q without Accept-Encoding", got)
	}
	if got := plain.Header().Get("Vary"); got != "Accept-Encoding" {
		t.Errorf("Vary = %q, want Accept-Encoding", got)
	}
	packed := serve(t, opts, http.MethodGet, "/index.html", http.Header{"Accept-Encoding": {"gzip, br"}})
	if got := packed.Header().Get("Content-Encoding"); got != "gzip" {
		t.Errorf("Content-Encoding = %q, want gzip", got)
	}
	body := packed.Body.Bytes()
	if len(body) == 0 || !strings.HasPrefix(string(body), "\x1f\x8b") {
		t.Error("body is not a gzip stream")
	}
}

func TestOnlyGetAndHead(t *testing.T) {
	t.Parallel()
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		got := serve(t, staticui.Options{}, method, "/", nil)
		if got.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s status = %d, want 405", method, got.Code)
		}
		if allow := got.Header().Get("Allow"); allow != "GET, HEAD" {
			t.Errorf("%s Allow = %q", method, allow)
		}
	}
}

func Test304KeepsTheSessionCookie(t *testing.T) {
	t.Parallel()
	opts := staticui.Options{Session: &http.Cookie{
		Name: "session", Value: "x", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}}
	first := serve(t, opts, http.MethodGet, "/", nil)
	etag := first.Header().Get("ETag")
	again := serve(t, opts, http.MethodGet, "/", http.Header{"If-None-Match": {etag}})
	if again.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want 304", again.Code)
	}
	if cookie := again.Header().Get("Set-Cookie"); !strings.HasPrefix(cookie, "session=x") {
		t.Errorf("304 Set-Cookie = %q, want the refreshed cookie", cookie)
	}
}

func TestNoIndexIsAnError(t *testing.T) {
	t.Parallel()
	_, err := staticui.New(fstest.MapFS{"assets/app.js": {Data: []byte("x")}}, staticui.Options{})
	if !errors.Is(err, staticui.ErrNoIndex) {
		t.Fatalf("err = %v, want ErrNoIndex", err)
	}
}

// get runs one GET against handler.
func get(t *testing.T, handler *staticui.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody))
	return recorder
}

func TestCustomIndexAndImmutableDir(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		"app.html":      {Data: []byte("shell")},
		"static/app.js": {Data: []byte("x")},
		"stable.txt":    {Data: []byte("stable")},
	}
	handler, err := staticui.New(fsys, staticui.Options{Index: "app.html", ImmutableDir: "static"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	recorder := get(t, handler, "/stable.txt")
	if recorder.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("a file outside the configured dir = %q, want no-cache", recorder.Header().Get("Cache-Control"))
	}
	recorder = get(t, handler, "/static/app.js")
	if !strings.Contains(recorder.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("a file inside the configured dir = %q, want immutable", recorder.Header().Get("Cache-Control"))
	}
	recorder = get(t, handler, "/")
	if body, _ := io.ReadAll(recorder.Result().Body); string(body) != "shell" {
		t.Errorf("body = %q, want the custom shell", body)
	}
}
