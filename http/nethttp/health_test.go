package nethttp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.ralva.dev/lib/http/nethttp"
)

func TestHealth(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	nethttp.Health().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", http.NoBody))

	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("Health = %d %q, want 200 ok", rec.Code, rec.Body.String())
	}
}

func TestReadiness(t *testing.T) {
	t.Parallel()

	ok := func(context.Context) error { return nil }
	fail := func(context.Context) error { return errors.New("db down") }

	rec := httptest.NewRecorder()
	nethttp.Readiness(map[string]nethttp.Check{"db": ok, "cache": ok}).
		ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ready", http.NoBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("all checks pass = %d, want 200", rec.Code)
	}
	if !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("all checks pass body = %q, want JSON", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	nethttp.Readiness(map[string]nethttp.Check{"db": fail, "cache": ok}).
		ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ready", http.NoBody))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("one check fails = %d, want 503", rec.Code)
	}

	var body struct {
		Failed map[string]string `json:"failed"`
		Status string            `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal readiness body: %v", err)
	}
	if body.Status != "unavailable" || body.Failed["db"] != "db down" || len(body.Failed) != 1 {
		t.Fatalf("readiness body = %+v", body)
	}
}

func TestReadinessTimeout(t *testing.T) {
	t.Parallel()

	slow := func(ctx context.Context) error {
		<-ctx.Done()

		return ctx.Err()
	}

	rec := httptest.NewRecorder()
	nethttp.ReadinessWithTimeout(10*time.Millisecond, map[string]nethttp.Check{"slow": slow}).
		ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ready", http.NoBody))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("hung check = %d, want 503", rec.Code)
	}
}
