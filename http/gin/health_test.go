package ginkit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/ginkit"
)

func healthRouter(handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/probe", handler)

	return r
}

func probe(r *gin.Engine, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, http.NoBody))

	return rec
}

func TestHealth(t *testing.T) {
	t.Parallel()

	rec := probe(healthRouter(ginkit.Health()), "/probe")
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("Health = %d %q, want 200 ok", rec.Code, rec.Body.String())
	}
}

func TestReadiness(t *testing.T) {
	t.Parallel()

	ok := func(context.Context) error { return nil }
	fail := func(context.Context) error { return errors.New("db down") }

	ready := probe(healthRouter(ginkit.Readiness(map[string]ginkit.Check{"db": ok})), "/probe")
	if ready.Code != http.StatusOK {
		t.Fatalf("ready = %d, want 200", ready.Code)
	}

	rec := probe(healthRouter(ginkit.Readiness(map[string]ginkit.Check{"db": fail})), "/probe")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("not ready = %d, want 503", rec.Code)
	}

	var body struct {
		Failed map[string]string `json:"failed"`
		Status string            `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal readiness body: %v", err)
	}
	if body.Status != "unavailable" || body.Failed["db"] != "db down" {
		t.Fatalf("readiness body = %+v", body)
	}
}

func TestReadinessWithTimeout(t *testing.T) {
	t.Parallel()

	slow := func(ctx context.Context) error {
		<-ctx.Done()

		return ctx.Err()
	}

	rec := probe(
		healthRouter(ginkit.ReadinessWithTimeout(10*time.Millisecond, map[string]ginkit.Check{"slow": slow})),
		"/probe",
	)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("hung check = %d, want 503", rec.Code)
	}
}

func TestQueryPageSize(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x?limit=999", http.NoBody)
	if got := ginkit.QueryPageSize(c, "limit", 50, 100); got != 100 {
		t.Fatalf("QueryPageSize = %d, want the 100 clamp", got)
	}

	c.Request = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x?page=0", http.NoBody)
	if got := ginkit.QueryPageNumber(c, "page", 1); got != 1 {
		t.Fatalf("QueryPageNumber = %d, want the 1 default", got)
	}
}

// pageCtx returns a fresh gin context for a URL, since gin caches parsed query
// values per context.
func pageCtx(rawURL string) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequestWithContext(context.Background(), http.MethodGet, rawURL, http.NoBody)

	return c
}

func TestQueryPageStrict(t *testing.T) {
	t.Parallel()

	if _, err := ginkit.QueryPageSizeStrict(pageCtx("/x?limit=999"), "limit", 20, 100); err == nil {
		t.Error("over-max page size: want an error")
	}
	if got, err := ginkit.QueryPageSizeStrict(pageCtx("/x?limit=20"), "limit", 20, 100); err != nil || got != 20 {
		t.Errorf("valid page size = %d, %v; want 20, nil", got, err)
	}
}
