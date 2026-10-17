package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ralvarezdev/restkit/httpx"
)

func spaApp() http.Handler {
	return httpx.SinglePageApp(fstest.MapFS{
		"index.html":      {Data: []byte("<html>console</html>")},
		"assets/app-1.js": {Data: []byte("console.log(1)")},
	})
}

func serveSPA(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, target, http.NoBody))

	return rec
}

func TestSinglePageAppServesTheShellAtTheRootWithoutCaching(t *testing.T) {
	t.Parallel()

	rec := serveSPA(t, spaApp(), http.MethodGet, "/")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "console") {
		t.Fatalf("got %d %q", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("shell Cache-Control = %q, want no-cache", got)
	}
}

func TestSinglePageAppCachesHashedAssetsForever(t *testing.T) {
	t.Parallel()

	rec := serveSPA(t, spaApp(), http.MethodGet, "/assets/app-1.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("asset Cache-Control = %q", got)
	}
}

func TestSinglePageAppLoadsTheShellForADeepLinkButNotForAMissingAsset(t *testing.T) {
	t.Parallel()

	if rec := serveSPA(t,
		spaApp(),
		http.MethodGet,
		"/users/42",
	); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), "console") {
		t.Errorf("deep link = %d %q", rec.Code, rec.Body)
	}
	if rec := serveSPA(t, spaApp(), http.MethodGet, "/assets/missing.js"); rec.Code != http.StatusNotFound {
		t.Errorf("missing asset = %d, want 404", rec.Code)
	}
}

func TestSinglePageAppOnlyAllowsReadMethods(t *testing.T) {
	t.Parallel()

	rec := serveSPA(t, spaApp(), http.MethodPost, "/")
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST = %d allow=%q, want 405 GET, HEAD", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestSinglePageAppWithoutABuildAnswers503(t *testing.T) {
	t.Parallel()

	if rec := serveSPA(t,
		httpx.SinglePageApp(fstest.MapFS{}),
		http.MethodGet,
		"/",
	); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("got %d %q, want 503", rec.Code, rec.Body)
	}
}
