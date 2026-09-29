package ginkit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/ratelimit"

	"github.com/ralvarezdev/ginkit"
)

// fakeLimiter returns a fixed Result/error regardless of key: these tests
// exercise the middleware's reaction, not the limiter's arithmetic.
type fakeLimiter struct {
	err    error
	result ratelimit.Result
}

func (f fakeLimiter) Allow(_ context.Context, _ string) (ratelimit.Result, error) {
	return f.result, f.err
}

func newRateLimitRouter(l ratelimit.Limiter, key func(*gin.Context) (string, bool)) (engine *gin.Engine, calls *int) {
	gin.SetMode(gin.TestMode)
	n := 0
	r := gin.New()
	r.Use(ginkit.RateLimit(l, key))
	r.GET("/x", func(c *gin.Context) {
		n++
		c.Status(http.StatusOK)
	})

	return r, &n
}

func constKey(_ *gin.Context) (string, bool) { return "user-1", true }

func doRateLimitRequest(r *gin.Engine) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", http.NoBody)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

func TestRateLimit_KeyNotOK_StopsWithoutLimiting(t *testing.T) {
	t.Parallel()
	key := func(c *gin.Context) (string, bool) {
		ginkit.Abort(c, http.StatusUnauthorized, "unauthorized")

		return "", false
	}
	r, calls := newRateLimitRouter(fakeLimiter{err: errors.New("must not be called")}, key)

	rec := doRateLimitRequest(r)

	assertResponse(t, rec, 401, `{"data":null,"message":"unauthorized","status":401}`)
	if *calls != 0 {
		t.Error("downstream handler was reached without a key")
	}
}

func TestRateLimit_Allowed_PassesThrough(t *testing.T) {
	t.Parallel()
	r, calls := newRateLimitRouter(fakeLimiter{result: ratelimit.Result{Allowed: true, Remaining: 5}}, constKey)

	rec := doRateLimitRequest(r)

	if rec.Code != http.StatusOK || *calls != 1 {
		t.Errorf("status = %d, calls = %d, want 200 and 1", rec.Code, *calls)
	}
}

func TestRateLimit_Denied_RespondsTooManyRequestsWithRetryAfter(t *testing.T) {
	t.Parallel()
	r, calls := newRateLimitRouter(
		fakeLimiter{result: ratelimit.Result{Allowed: false, RetryAfter: 2500 * time.Millisecond}},
		constKey,
	)

	rec := doRateLimitRequest(r)

	assertResponse(t, rec, 429, `{"data":null,"message":"too many requests","status":429}`)
	if *calls != 0 {
		t.Error("downstream handler was reached despite being rate-limited")
	}
	if got := rec.Header().Get("Retry-After"); got != "3" {
		t.Errorf("Retry-After = %q, want 3 (2.5s rounded up)", got)
	}
}

func TestRateLimit_Denied_WholeSecondsNotRounded(t *testing.T) {
	t.Parallel()
	r, _ := newRateLimitRouter(
		fakeLimiter{result: ratelimit.Result{RetryAfter: 2 * time.Second}}, constKey,
	)

	if got := doRateLimitRequest(r).Header().Get("Retry-After"); got != "2" {
		t.Errorf("Retry-After = %q, want 2", got)
	}
}

func TestRateLimit_LimiterError_FailsOpen(t *testing.T) {
	t.Parallel()
	r, calls := newRateLimitRouter(fakeLimiter{err: errors.New("valkey unreachable")}, constKey)

	rec := doRateLimitRequest(r)

	if rec.Code != http.StatusOK || *calls != 1 {
		t.Errorf("status = %d, calls = %d, want 200 and 1", rec.Code, *calls)
	}
}
