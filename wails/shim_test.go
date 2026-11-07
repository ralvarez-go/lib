package wailskit

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
)

func mapFS(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for name, data := range files {
		m[name] = &fstest.MapFile{Data: []byte(data)}
	}

	return m
}

func testProxy(t *testing.T) ProxyConfig {
	t.Helper()
	srv := httptest.NewServer(nil)
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	return ProxyConfig{Target: target}
}

func TestFetchShimRoutes(t *testing.T) {
	t.Parallel()
	script := FetchShim([]string{"/v1/", "GET /health"})
	if !strings.HasPrefix(script, "<script>") || !strings.HasSuffix(script, "</script>") {
		t.Fatalf("not a script element: %.40s", script)
	}
	if strings.Contains(script, "__ROUTES__") {
		t.Fatal("the routes placeholder was not replaced")
	}
	for _, want := range []string{`{"path":"/v1/","prefix":true}`, `{"path":"/health","prefix":false}`, "wailskit.Fetcher.Fetch"} {
		if !strings.Contains(script, want) {
			t.Errorf("script is missing %s", want)
		}
	}
}

func TestHandlerInjectsShimOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	page := map[string]string{"index.html": "<html><head></head><body>app</body></html>"}
	for _, on := range []bool{false, true} {
		h, _, err := Handler(Config{Assets: mapFS(page), Routes: []string{"/v1/"}, API: testProxy(t), FetchShim: on})
		if err != nil {
			t.Fatal(err)
		}
		_, body := get(t, h, "/login")
		if got := strings.Contains(body, "wailskit.Fetcher.Fetch"); got != on {
			t.Errorf("FetchShim=%v: shim present = %v", on, got)
		}
		_, js := get(t, h, "/v1/x")
		if strings.Contains(js, "<script>") {
			t.Error("the shim leaked into an API response")
		}
	}
}
