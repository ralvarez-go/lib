package lifecycle_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.ralva.dev/lib/lifecycle"
)

// startServe runs Serve in the background and returns the bound address and
// the channel carrying its result.
func startServe(
	ctx context.Context,
	t *testing.T,
	srv *http.Server,
	cfg lifecycle.Config,
) (addr string, done <-chan error) {
	t.Helper()
	addrCh := make(chan net.Addr, 1)
	cfg.Logger = quiet()
	cfg.OnListening = func(a net.Addr) { addrCh <- a }
	result := make(chan error, 1)
	go func() { result <- lifecycle.Serve(ctx, srv, cfg) }()
	select {
	case a := <-addrCh:
		return a.String(), result
	case err := <-result:
		t.Fatalf("Serve returned before listening: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for OnListening")
	}
	return "", nil
}

func TestServeGracefulShutdown(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	srv := &http.Server{
		Addr:              "127.0.0.1:0",
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}),
	}
	addr, done := startServe(ctx, t, srv, lifecycle.Config{})

	code, body, err := fetch(ctx, http.DefaultClient, "http://"+addr)
	if err != nil || code != http.StatusOK || body != "ok" {
		t.Fatalf("response = %d %q %v", code, body, err)
	}

	cancel()
	if err := recv(t, done, "Serve"); err != nil {
		t.Fatalf("Serve = %v, want nil", err)
	}
	if _, _, err := fetch(t.Context(), http.DefaultClient, "http://"+addr); err == nil {
		t.Fatal("server still accepting after shutdown")
	}
}

func TestServeBindErrorIsReturnedPromptly(t *testing.T) {
	t.Parallel()
	occupied := newListener(t)
	defer occupied.Close()

	started := false
	start := time.Now()
	err := lifecycle.Serve(
		t.Context(),
		&http.Server{Addr: occupied.Addr().String(), ReadHeaderTimeout: time.Second},
		lifecycle.Config{
			Logger:      quiet(),
			OnListening: func(net.Addr) { started = true },
		},
	)
	if err == nil {
		t.Fatal("Serve = nil, want bind error")
	}
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("err = %v, want EADDRINUSE", err)
	}
	if started {
		t.Fatal("OnListening called despite bind failure")
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("bind error took %s", d)
	}
}

func TestServeInvalidAddress(t *testing.T) {
	t.Parallel()
	err := lifecycle.Serve(
		t.Context(),
		&http.Server{Addr: "not-an-address", ReadHeaderTimeout: time.Second},
		lifecycle.Config{Logger: quiet()},
	)
	if err == nil || !strings.Contains(err.Error(), "listen on not-an-address") {
		t.Fatalf("err = %v", err)
	}
}

func TestServeWaitsForInFlightRequests(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	entered := make(chan struct{})
	release := make(chan struct{})
	srv := &http.Server{
		Addr:              "127.0.0.1:0",
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(entered)
			<-release
			_, _ = w.Write([]byte("finished"))
		}),
	}
	addr, done := startServe(ctx, t, srv, lifecycle.Config{ShutdownTimeout: 5 * time.Second})

	type result struct {
		err  error
		body string
	}
	res := make(chan result, 1)
	go func() {
		_, body, err := fetch(t.Context(), http.DefaultClient, "http://"+addr)
		res <- result{err: err, body: body}
	}()
	recv(t, entered, "handler entry")

	cancel()
	select {
	case err := <-done:
		t.Fatalf("Serve returned (%v) while a request was in flight", err)
	case <-time.After(200 * time.Millisecond):
	}

	close(release)
	if r := recv(t, res, "response"); r.err != nil || r.body != "finished" {
		t.Fatalf("response = %+v", r)
	}
	if err := recv(t, done, "Serve"); err != nil {
		t.Fatalf("Serve = %v", err)
	}
}

func TestServeShutdownTimeoutForcesClose(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	entered := make(chan struct{})
	srv := &http.Server{
		Addr:              "127.0.0.1:0",
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			close(entered)
			<-r.Context().Done() // released only when the connection is closed
		}),
	}
	addr, done := startServe(ctx, t, srv, lifecycle.Config{ShutdownTimeout: 100 * time.Millisecond})

	go func() {
		_, _, _ = fetch(t.Context(), http.DefaultClient, "http://"+addr)
	}()
	recv(t, entered, "handler entry")

	cancel()
	err := recv(t, done, "Serve")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Serve = %v, want DeadlineExceeded", err)
	}
}

func TestServeContextAlreadyCanceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	called := false
	cfg := lifecycle.Config{Logger: quiet(), OnListening: func(net.Addr) { called = true }}
	if err := lifecycle.Serve(ctx, &http.Server{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}, cfg); err != nil {
		t.Fatalf("Serve = %v", err)
	}

	ln := newListener(t)
	if err := lifecycle.ServeListener(ctx, &http.Server{ReadHeaderTimeout: time.Second}, ln, cfg); err != nil {
		t.Fatalf("ServeListener = %v", err)
	}
	if called {
		t.Fatal("OnListening called with canceled context")
	}
	if _, err := ln.Accept(); err == nil {
		t.Fatal("listener should have been closed")
	}
}

func TestServeListener(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	ln := newListener(t)
	got := make(chan net.Addr, 1)
	done := make(chan error, 1)
	go func() {
		done <- lifecycle.ServeListener(
			ctx,
			&http.Server{ReadHeaderTimeout: time.Second, Handler: http.NotFoundHandler()},
			ln,
			lifecycle.Config{
				Logger:      quiet(),
				Name:        "test",
				OnListening: func(a net.Addr) { got <- a },
			},
		)
	}()
	if a := recv(t, got, "OnListening"); a.String() != ln.Addr().String() {
		t.Fatalf("addr = %v, want %v", a, ln.Addr())
	}
	cancel()
	if err := recv(t, done, "ServeListener"); err != nil {
		t.Fatal(err)
	}
}

func TestServeExternalShutdownIsNotAnError(t *testing.T) {
	t.Parallel()
	srv := &http.Server{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}
	_, done := startServe(t.Context(), t, srv, lifecycle.Config{})
	_ = srv.Close()
	if err := recv(t, done, "Serve"); err != nil {
		t.Fatalf("Serve = %v, want nil for http.ErrServerClosed", err)
	}
}

func TestServeTLS(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	// Borrow the self-signed certificate of httptest.
	ts := httptest.NewUnstartedServer(nil)
	ts.StartTLS()
	client := ts.Client()
	tlsCfg := ts.TLS.Clone()
	ts.Close()

	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("secure"))
	})
	srv := &http.Server{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second, TLSConfig: tlsCfg, Handler: handler}
	addr, done := startServe(ctx, t, srv, lifecycle.Config{TLS: true})

	if code, body, err := fetch(ctx, client, "https://"+addr); err != nil || code != http.StatusOK || body != "secure" {
		t.Fatalf("response = %d %q %v", code, body, err)
	}
	client.CloseIdleConnections()

	cancel()
	if err := recv(t, done, "Serve"); err != nil {
		t.Fatal(err)
	}
}

func TestServeTLSWithoutCertificateFails(t *testing.T) {
	t.Parallel()
	srv := &http.Server{Addr: "127.0.0.1:0", ReadHeaderTimeout: time.Second}
	err := lifecycle.Serve(t.Context(), srv, lifecycle.Config{Logger: quiet(), TLS: true})
	if err == nil {
		t.Fatal("want error for TLS without certificate")
	}
}
