package mcphttp_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ralvarezdev/mcpkit/mcphttp"
)

// tag appends name to the X-Trail header on the way in, so a test reads the
// order the middleware ran in.
func tag(name string) mcphttp.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Add("X-Trail", name)
			next.ServeHTTP(w, r)
		})
	}
}

func get(t *testing.T, h http.Handler, path string) (rec *httptest.ResponseRecorder, trail string) {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, http.NoBody)
	rec = httptest.NewRecorder()
	wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r)
		trail = strings.Join(r.Header.Values("X-Trail"), ",")
	})
	wrapped.ServeHTTP(rec, req)

	return rec, trail
}

func TestHandlerRunsBeforeAuthThenAfterAround(t *testing.T) {
	t.Parallel()

	mcp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Add("X-Trail", "mcp")
		w.WriteHeader(http.StatusOK)
	})
	h := mcphttp.Handler(mcphttp.Config{
		MCP:    mcp,
		Before: []mcphttp.Middleware{tag("host"), tag("origin"), tag("address")},
		Auth:   tag("auth"),
		After:  []mcphttp.Middleware{tag("user")},
	})

	rec, trail := get(t, h, "/mcp")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if want := "host,origin,address,auth,user,mcp"; trail != want {
		t.Errorf("order = %q, want %q", trail, want)
	}
}

func TestHealthIsOutsideEveryGuard(t *testing.T) {
	t.Parallel()

	refuse := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	}
	h := mcphttp.Handler(mcphttp.Config{
		MCP:    http.NotFoundHandler(),
		Before: []mcphttp.Middleware{refuse},
		Auth:   refuse,
	})

	if rec, _ := get(t, h, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("/healthz = %d, want 200 with every guard refusing", rec.Code)
	}
	if rec, _ := get(t, h, "/mcp"); rec.Code != http.StatusTeapot {
		t.Errorf("/mcp = %d, want the guard's answer", rec.Code)
	}
}

func TestHandlerCustomPaths(t *testing.T) {
	t.Parallel()

	h := mcphttp.Handler(mcphttp.Config{
		MCP: http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) },
		),
		Path:       "/rpc",
		HealthPath: "/up",
	})
	if rec, _ := get(t, h, "/rpc"); rec.Code != http.StatusAccepted {
		t.Errorf("/rpc = %d", rec.Code)
	}
	if rec, _ := get(t, h, "/up"); rec.Code != http.StatusOK {
		t.Errorf("/up = %d", rec.Code)
	}
	if rec, _ := get(t, h, "/mcp"); rec.Code != http.StatusNotFound {
		t.Errorf("/mcp = %d, want 404 once the path moved", rec.Code)
	}
}

func TestServeListensAndStopsWithTheContext(t *testing.T) {
	t.Parallel()

	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- mcphttp.Serve(ctx, mcphttp.Config{
			Addr: addr, MCP: http.NotFoundHandler(), ShutdownTimeout: time.Second,
		})
	}()

	var resp *http.Response
	for range 50 {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/healthz", http.NoBody)
		if resp, err = http.DefaultClient.Do(req); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("server never came up: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("/healthz = %d", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve after cancel = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after the context ended")
	}
}

func TestServeRefusesAMissingAddressOrHandler(t *testing.T) {
	t.Parallel()

	if err := mcphttp.Serve(context.Background(), mcphttp.Config{MCP: http.NotFoundHandler()}); err == nil {
		t.Error("no address was accepted")
	}
	if err := mcphttp.Serve(context.Background(), mcphttp.Config{Addr: "127.0.0.1:0"}); err == nil {
		t.Error("no handler was accepted")
	}
}
