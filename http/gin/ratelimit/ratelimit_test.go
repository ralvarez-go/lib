package ratelimit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gkratelimit "github.com/ralvarezdev/ginkit/ratelimit"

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

type policyLimiter struct{ fakeLimiter }

// refundingLimiter records the keys it was asked to refund.
type refundingLimiter struct {
	refundErr error
	refunded  []string
	allow     ratelimit.Result
}

func (r *refundingLimiter) Allow(_ context.Context, _ string) (ratelimit.Result, error) {
	return r.allow, nil
}

func (f fakeLimiter) Allow(_ context.Context, _ string) (ratelimit.Result, error) {
	return f.result, f.err
}

func newRateLimitRouter(l ratelimit.Limiter, key func(*gin.Context) (string, bool)) (engine *gin.Engine, calls *int) {
	gin.SetMode(gin.TestMode)
	n := 0
	r := gin.New()
	r.Use(gkratelimit.New(l, key))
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

func (policyLimiter) Policy() ratelimit.Policy {
	return ratelimit.Policy{Quota: 10, Window: 1500 * time.Millisecond}
}

func rateRouter(l ratelimit.Limiter, opts gkratelimit.Options) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gkratelimit.With(l, constKey, opts))
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	return r
}

func TestRateLimitWith_HeadersAllowed(t *testing.T) {
	t.Parallel()
	l := policyLimiter{fakeLimiter{result: ratelimit.Result{
		Allowed: true, Limit: 10, Remaining: 7, Reset: 2500 * time.Millisecond,
	}}}
	rec := doRateLimitRequest(rateRouter(l, gkratelimit.Options{Headers: true}))
	if got := rec.Header().Get("RateLimit-Policy"); got != `"default";q=10;w=2` {
		t.Fatalf("RateLimit-Policy = %q", got)
	}
	if got := rec.Header().Get("RateLimit"); got != `"default";r=7;t=3` {
		t.Fatalf("RateLimit = %q", got)
	}
}

func TestRateLimitWith_HeadersDenied(t *testing.T) {
	t.Parallel()
	l := fakeLimiter{result: ratelimit.Result{
		Limit: 5, Reset: 4 * time.Second, RetryAfter: 1200 * time.Millisecond,
	}}
	rec := doRateLimitRequest(rateRouter(l, gkratelimit.Options{Headers: true, PolicyName: "burst"}))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("RateLimit-Policy"); got != `"burst";q=5` {
		t.Fatalf("RateLimit-Policy = %q", got)
	}
	if got := rec.Header().Get("RateLimit"); got != `"burst";r=0;t=4` {
		t.Fatalf("RateLimit = %q", got)
	}
	if got := rec.Header().Get("Retry-After"); got != "2" {
		t.Fatalf("Retry-After = %q", got)
	}
}

func TestRateLimitWith_HeadersOffOrUnknownLimit(t *testing.T) {
	t.Parallel()
	allowed := fakeLimiter{result: ratelimit.Result{Allowed: true, Limit: 10, Remaining: 1}}
	rec := doRateLimitRequest(rateRouter(allowed, gkratelimit.Options{}))
	if rec.Header().Get("RateLimit") != "" || rec.Header().Get("RateLimit-Policy") != "" {
		t.Fatal("headers set while disabled")
	}
	unknown := fakeLimiter{result: ratelimit.Result{Allowed: true}}
	rec = doRateLimitRequest(rateRouter(unknown, gkratelimit.Options{Headers: true}))
	if rec.Header().Get("RateLimit") != "" {
		t.Fatal("headers set with unknown limit")
	}
}

func TestRateLimit_KeyNotOKWithoutAbort_FailsClosed(t *testing.T) {
	t.Parallel()
	key := func(_ *gin.Context) (string, bool) { return "", false }
	r, calls := newRateLimitRouter(fakeLimiter{err: errors.New("must not be called")}, key)

	rec := doRateLimitRequest(r)

	if rec.Code != http.StatusInternalServerError || *calls != 0 {
		t.Errorf("status = %d, calls = %d, want 500 and 0", rec.Code, *calls)
	}
}

func TestRateLimitWith_FailClosed_LimiterError(t *testing.T) {
	t.Parallel()
	r := rateRouter(fakeLimiter{err: errors.New("valkey unreachable")}, gkratelimit.Options{FailClosed: true})

	rec := doRateLimitRequest(r)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("missing Retry-After")
	}
}

func TestRateLimitWith_PolicyNameIsValidSFString(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, want string }{
		{"login", `"login"`},
		{`a"b\c`, `"a\"b\\c"`},
		{"café", `"default"`},
		{"nul\x00", `"default"`},
		{"tab\t", `"default"`},
		{"", `"default"`},
	}
	for _, tc := range tests {
		r := rateRouter(
			fakeLimiter{result: ratelimit.Result{Allowed: true, Limit: 5, Remaining: 4}},
			gkratelimit.Options{Headers: true, PolicyName: tc.name},
		)
		rec := doRateLimitRequest(r)
		if got := rec.Header().Get("RateLimit-Policy"); !strings.HasPrefix(got, tc.want+";q=5") {
			t.Errorf("name %q: RateLimit-Policy = %q, want prefix %s", tc.name, got, tc.want)
		}
		if got := rec.Header().Get("RateLimit"); !strings.HasPrefix(got, tc.want+";r=4") {
			t.Errorf("name %q: RateLimit = %q, want prefix %s", tc.name, got, tc.want)
		}
	}
}

func (r *refundingLimiter) Refund(_ context.Context, key string) error {
	r.refunded = append(r.refunded, key)

	return r.refundErr
}

func newRefundRouter(l ratelimit.Limiter, when func(*gin.Context) bool, status int) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gkratelimit.With(l, constKey, gkratelimit.Options{RefundWhen: when}))
	r.GET("/x", func(c *gin.Context) { c.Status(status) })

	return r
}

func TestRateLimitWith_RefundNotModified_RefundsA304(t *testing.T) {
	t.Parallel()
	l := &refundingLimiter{allow: ratelimit.Result{Allowed: true}}
	r := newRefundRouter(l, gkratelimit.RefundNotModified, http.StatusNotModified)

	rec := doRateLimitRequest(r)

	if rec.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want 304", rec.Code)
	}
	if len(l.refunded) != 1 || l.refunded[0] != "user-1" {
		t.Errorf("refunded = %v, want [user-1]", l.refunded)
	}
}

func TestRateLimitWith_RefundNotModified_KeepsTheTokenForARealResponse(t *testing.T) {
	t.Parallel()
	l := &refundingLimiter{allow: ratelimit.Result{Allowed: true}}
	r := newRefundRouter(l, gkratelimit.RefundNotModified, http.StatusOK)

	doRateLimitRequest(r)

	if len(l.refunded) != 0 {
		t.Errorf("refunded = %v, want none for a 200", l.refunded)
	}
}

func TestRateLimitWith_NoRefundWhenOptionUnset(t *testing.T) {
	t.Parallel()
	l := &refundingLimiter{allow: ratelimit.Result{Allowed: true}}
	r := newRefundRouter(l, nil, http.StatusNotModified)

	doRateLimitRequest(r)

	if len(l.refunded) != 0 {
		t.Errorf("refunded = %v, want none without RefundWhen", l.refunded)
	}
}

func TestRateLimitWith_DeniedRequestIsNeverRefunded(t *testing.T) {
	t.Parallel()
	l := &refundingLimiter{allow: ratelimit.Result{Allowed: false}}
	r := newRefundRouter(l, func(*gin.Context) bool { return true }, http.StatusNotModified)

	rec := doRateLimitRequest(r)

	if rec.Code != http.StatusTooManyRequests || len(l.refunded) != 0 {
		t.Errorf("status = %d, refunded = %v, want 429 and none", rec.Code, l.refunded)
	}
}

func TestRateLimitWith_RefundFailureDoesNotFailTheRequest(t *testing.T) {
	t.Parallel()
	l := &refundingLimiter{
		allow:     ratelimit.Result{Allowed: true},
		refundErr: errors.New("store down"),
	}
	r := newRefundRouter(l, gkratelimit.RefundNotModified, http.StatusNotModified)

	if rec := doRateLimitRequest(r); rec.Code != http.StatusNotModified {
		t.Errorf("status = %d, want the handler's 304", rec.Code)
	}
}

func TestRateLimitWith_RefundIsIgnoredByALimiterThatCannotRefund(t *testing.T) {
	t.Parallel()
	r := newRefundRouter(
		fakeLimiter{result: ratelimit.Result{Allowed: true}},
		gkratelimit.RefundNotModified,
		http.StatusNotModified,
	)

	if rec := doRateLimitRequest(r); rec.Code != http.StatusNotModified {
		t.Errorf("status = %d, want 304", rec.Code)
	}
}

// failingRefunder fails Allow and records Refund, as a limiter whose store went
// down mid-request would.
type failingRefunder struct {
	refunded []string
}

func (*failingRefunder) Allow(context.Context, string) (ratelimit.Result, error) {
	return ratelimit.Result{}, errors.New("valkey unreachable")
}

func (f *failingRefunder) Refund(_ context.Context, key string) error {
	f.refunded = append(f.refunded, key)

	return nil
}

func TestRateLimitWith_LimiterErrorFailsOpenWithoutRefunding(t *testing.T) {
	t.Parallel()
	l := &failingRefunder{}
	r := newRefundRouter(l, gkratelimit.RefundNotModified, http.StatusNotModified)

	rec := doRateLimitRequest(r)

	if rec.Code != http.StatusNotModified {
		t.Errorf("status = %d, want the handler's 304: the request failed open", rec.Code)
	}
	if len(l.refunded) != 0 {
		t.Errorf("refunded = %v: no token was spent, so none may be given back", l.refunded)
	}
}

func TestRateLimitWith_FailClosedReportsTheOutageAs503(t *testing.T) {
	t.Parallel()
	l := &failingRefunder{}
	r := rateRouter(l, gkratelimit.Options{FailClosed: true, RefundWhen: gkratelimit.RefundNotModified})

	rec := doRateLimitRequest(r)

	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "5" {
		t.Errorf("status = %d, Retry-After = %q, want 503 and 5", rec.Code, rec.Header().Get("Retry-After"))
	}
	if len(l.refunded) != 0 {
		t.Errorf("refunded = %v, want none", l.refunded)
	}
}
