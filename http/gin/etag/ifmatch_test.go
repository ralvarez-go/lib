package etag_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gketag "github.com/ralvarezdev/ginkit/etag"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit/etag"
)

// ifMatchEngine serves PUT /x through IfMatch against a resource last modified
// at current, and counts how often the write after it ran.
func ifMatchEngine(current time.Time) (engine *gin.Engine, writes *int) {
	gin.SetMode(gin.TestMode)
	count := 0
	h := func(c *gin.Context) {
		if !gketag.IfMatch(c, current) {
			return
		}
		count++
		c.Status(http.StatusNoContent)
	}
	engine = gin.New()
	engine.PUT("/x", h)
	engine.DELETE("/x", h)

	return engine, &count
}

func withIfMatch(t *testing.T, e *gin.Engine, method, header string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, "/x", http.NoBody)
	if header != "" {
		req.Header.Set("If-Match", header)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	return rec
}

func TestIfMatch(t *testing.T) {
	t.Parallel()
	current := time.Date(2026, 10, 10, 12, 30, 0, 123456000, time.UTC)
	stale := current.Add(-time.Second)

	tests := []struct {
		name       string
		method     string
		header     string
		wantStatus int
		wantWrites int
	}{
		{"current version proceeds", http.MethodPut, etag.Encode(current), http.StatusNoContent, 1},
		{"stale version is refused", http.MethodPut, etag.Encode(stale), http.StatusPreconditionFailed, 0},
		{"no header proceeds (the guard is opt-in)", http.MethodPut, "", http.StatusNoContent, 1},
		{"star matches any existing resource", http.MethodPut, "*", http.StatusNoContent, 1},
		{"a list holding the current version proceeds", http.MethodPut,
			etag.Encode(stale) + ", " + etag.Encode(current), http.StatusNoContent, 1},
		{"a list of only stale versions is refused", http.MethodPut,
			etag.Encode(stale) + ", " + etag.Encode(stale.Add(-time.Hour)), http.StatusPreconditionFailed, 0},
		{"an opaque tag cannot be a version and is refused", http.MethodPut,
			etag.Weak("p1", "t1"), http.StatusPreconditionFailed, 0},
		{"garbage is refused, not guessed at", http.MethodPut, "not a tag", http.StatusPreconditionFailed, 0},
		{"applies to DELETE too", http.MethodDelete, etag.Encode(stale), http.StatusPreconditionFailed, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, writes := ifMatchEngine(current)

			rec := withIfMatch(t, e, tt.method, tt.header)

			if rec.Code != tt.wantStatus || *writes != tt.wantWrites {
				t.Fatalf("status=%d writes=%d, want %d, %d", rec.Code, *writes, tt.wantStatus, tt.wantWrites)
			}
		})
	}
}

func TestIfMatch_refusalCarriesTheCurrentTagAndAProblem(t *testing.T) {
	t.Parallel()
	current := time.Date(2026, 10, 10, 12, 30, 0, 0, time.UTC)
	e, _ := ifMatchEngine(current)

	rec := withIfMatch(t, e, http.MethodPut, etag.Encode(current.Add(-time.Minute)))

	if got := rec.Header().Get("ETag"); got != etag.Encode(current) {
		t.Errorf("ETag = %q, want the current version %q so the client can reconcile", got, etag.Encode(current))
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
}
