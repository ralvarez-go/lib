package lifecycle_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"testing"
	"time"
)

// TestMain fails the run if goroutines started by the tests are still
// running once every test has finished, which catches leaked servers,
// signal watchers and group workers.
func TestMain(m *testing.M) {
	// The os/signal loop goroutine is permanent once started; start it now so
	// it is part of the baseline.
	prime := make(chan os.Signal, 1)
	signal.Notify(prime, os.Interrupt)
	signal.Stop(prime)
	before := runtime.NumGoroutine()

	code := m.Run()

	http.DefaultClient.CloseIdleConnections()
	awaitGoroutineDrain(before, 3*time.Second)
	if after := runtime.NumGoroutine(); after > before && code == 0 {
		buf := make([]byte, 1<<16)
		buf = buf[:runtime.Stack(buf, true)]
		fmt.Fprintf(os.Stderr, "goroutine leak: %d before, %d after\n%s\n", before, after, buf)
		code = 1
	}
	os.Exit(code)
}

// awaitGoroutineDrain polls until the goroutine count is back to before,
// bounded by wait; the deadline only bounds a hang.
func awaitGoroutineDrain(before int, wait time.Duration) {
	deadline := time.Now().Add(wait)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
}

// quiet returns a logger that discards everything.
func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

// newListener opens a loopback listener on a free port.
func newListener(t *testing.T) net.Listener {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

// fetch performs a GET and returns the status code and body.
func fetch(ctx context.Context, client *http.Client, url string) (code int, body string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return 0, "", fmt.Errorf("new request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), err
}

// recv waits for a value on ch or fails the test.
func recv[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}
