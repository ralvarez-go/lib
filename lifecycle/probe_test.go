package lifecycle_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.ralva.dev/lib/lifecycle"
)

func TestProbe(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc(
		"/down",
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
	)
	mux.HandleFunc(
		"/login",
		func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/ok", http.StatusFound) },
	)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctx := context.Background()
	if err := lifecycle.Probe(ctx, srv.URL+"/ok"); err != nil {
		t.Errorf("a 200 is healthy: %v", err)
	}
	if err := lifecycle.Probe(ctx, srv.URL+"/down"); err == nil {
		t.Error("a 503 reported healthy")
	}
	if err := lifecycle.Probe(ctx, srv.URL+"/login"); err == nil {
		t.Error("a redirect (a proxy's login page) reported healthy")
	}

	closed := httptest.NewServer(http.NotFoundHandler())
	url := closed.URL
	closed.Close()
	if err := lifecycle.Probe(ctx, url); err == nil {
		t.Error("an unreachable server reported healthy")
	}
}

func TestProbeHonorsTheContextDeadline(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(func() { close(release); srv.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := lifecycle.Probe(ctx, srv.URL); err == nil {
		t.Fatal("a hung server reported healthy")
	}
	if time.Since(start) > 2*time.Second {
		t.Error("the probe outlived its deadline")
	}
}
