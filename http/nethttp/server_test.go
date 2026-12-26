package nethttp_test

import (
	"context"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.ralva.dev/lib/http/nethttp"
)

func TestNewServer_mountsStandardEndpoints(t *testing.T) {
	t.Parallel()

	srv := nethttp.NewServer(nethttp.ServerConfig{
		Logger: quiet(),
		Metrics: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("metrics"))
		}),
		Readiness: map[string]nethttp.Check{
			"database": func(context.Context) error { return errors.New("down") },
		},
	})

	assertEndpoint(t, srv, "/healthz", http.StatusOK, "ok")
	assertEndpoint(t, srv, "/metrics", http.StatusOK, "metrics")
	assertEndpoint(t, srv, "/readyz", http.StatusServiceUnavailable, "database")
	assertEndpoint(t, srv, "/nope", http.StatusNotFound, "")
}

// assertEndpoint drives the server's handler directly and checks the status,
// the optional body fragment and the correlation id.
func assertEndpoint(t *testing.T, srv *nethttp.Server, path string, want int, body string) {
	t.Helper()

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody))

	if rec.Code != want {
		t.Fatalf("%s: status = %d, want %d", path, rec.Code, want)
	}
	if body != "" && !strings.Contains(rec.Body.String(), body) {
		t.Fatalf("%s: body %q does not contain %q", path, rec.Body.String(), body)
	}
	if got := rec.Header().Get(nethttp.RequestIDHeader); got == "" {
		t.Fatalf("%s: response carries no request id", path)
	}
}

func TestNewServer_mountsApplicationHandler(t *testing.T) {
	t.Parallel()

	srv := nethttp.NewServer(nethttp.ServerConfig{
		Logger: quiet(),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("app:" + html.EscapeString(r.URL.Path)))
		}),
	})

	assertEndpoint(t, srv, "/anything", http.StatusOK, "app:/anything")
	assertEndpoint(t, srv, "/healthz", http.StatusOK, "ok")
}

func TestNewServer_recoversPanics(t *testing.T) {
	t.Parallel()

	srv := nethttp.NewServer(nethttp.ServerConfig{Logger: quiet()})
	srv.Mux().HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/boom", http.NoBody))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("content type = %q", got)
	}
}

func TestServer_Serve_bindsAndShutsDown(t *testing.T) {
	t.Parallel()

	bound := make(chan net.Addr, 1)
	srv := nethttp.NewServer(nethttp.ServerConfig{
		Name:   "test",
		Addr:   "127.0.0.1:0",
		Logger: quiet(),
		OnListening: func(addr net.Addr) {
			bound <- addr
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()

	addr := <-bound
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+addr.String()+"/healthz", http.NoBody)
	if err != nil {
		cancel()
		t.Fatalf("new request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatalf("get /healthz: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Serve: %v", err)
	}
	if got := srv.HTTPServer().ReadHeaderTimeout; got == 0 {
		t.Fatal("default header timeout was not applied")
	}
}
