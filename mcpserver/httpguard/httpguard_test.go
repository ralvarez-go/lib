package httpguard_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ralvarezdev/ratelimit"
	ratelimitmem "github.com/ralvarezdev/ratelimit/memory"

	"github.com/ralvarezdev/mcpkit/httpguard"
)

var ok = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

type failingLimiter struct{}

func do(h http.Handler, host, remote string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/mcp", http.NoBody)
	req.Host = host
	req.RemoteAddr = remote
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func (failingLimiter) Allow(context.Context, string) (ratelimit.Result, error) {
	return ratelimit.Result{}, errors.New("store down")
}

func TestClientIP(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
	req.RemoteAddr = "172.18.0.5:4000"

	if got := httpguard.ClientIP(req, ""); got != "172.18.0.5" {
		t.Errorf("no platform = %q, want the peer", got)
	}
	req.Header.Set("CF-Connecting-IP", "203.0.113.7")
	if got := httpguard.ClientIP(req, "CF-Connecting-IP"); got != "203.0.113.7" {
		t.Errorf("trusted header = %q", got)
	}
	if got := httpguard.ClientIP(req, ""); got != "172.18.0.5" {
		t.Errorf("header ignored unless trusted: got %q", got)
	}
	req.Header.Set("CF-Connecting-IP", "not-an-ip")
	if got := httpguard.ClientIP(req, "CF-Connecting-IP"); got != "172.18.0.5" {
		t.Errorf("garbage header = %q, want the peer", got)
	}
	req.Header.Set("CF-Connecting-IP", "2001:db8::7")
	if got := httpguard.ClientIP(req, "CF-Connecting-IP"); got != "2001:db8::7" {
		t.Errorf("IPv6 header = %q", got)
	}
	req.RemoteAddr = "no-port"
	if got := httpguard.ClientIP(req, ""); got != "no-port" {
		t.Errorf("unparsable peer = %q, want it unchanged", got)
	}
}

func TestHostGuard(t *testing.T) {
	t.Parallel()

	h := httpguard.HostGuard([]string{"gym.example.app", " Localhost "})(ok)
	for _, c := range []struct {
		host string
		want int
	}{
		{"gym.example.app", http.StatusOK},
		{"GYM.example.app", http.StatusOK},
		{"localhost:40044", http.StatusOK},
		{"evil.example", http.StatusMisdirectedRequest},
		{"gym.example.app.evil.example", http.StatusMisdirectedRequest},
		{"", http.StatusMisdirectedRequest},
	} {
		if got := do(h, c.host, "192.0.2.1:1", nil).Code; got != c.want {
			t.Errorf("Host %q = %d, want %d", c.host, got, c.want)
		}
	}

	if got := do(httpguard.HostGuard(nil)(ok), "anything.example", "192.0.2.1:1", nil).Code; got != http.StatusOK {
		t.Errorf("empty list = %d, want 200 (opt-in)", got)
	}
}

//nolint:ireturn // the memory limiter is handed over as the interface the guard takes
func bucket(t *testing.T, burst int) ratelimit.Limiter {
	t.Helper()

	l, err := ratelimitmem.New(ratelimit.Config{Rate: 0.001, Burst: burst})
	if err != nil {
		t.Fatalf("limiter: %v", err)
	}

	return l
}

func TestRateLimitByAddress(t *testing.T) {
	t.Parallel()

	h := httpguard.RateLimit(httpguard.LimitConfig{Limiter: bucket(t, 3), Key: httpguard.IPKey("")})(ok)

	var limited int
	for range 10 {
		rec := do(h, "gym", "203.0.113.9:5000", nil)
		if rec.Code == http.StatusTooManyRequests {
			limited++
			if rec.Header().Get("Retry-After") == "" {
				t.Error("429 without Retry-After")
			}
		}
	}
	if limited != 7 {
		t.Errorf("limited %d of 10, want 7 (burst 3)", limited)
	}
	if got := do(h, "gym", "198.51.100.2:5000", nil).Code; got != http.StatusOK {
		t.Errorf("another address = %d, want its own bucket", got)
	}
}

func TestRateLimitTrustedPlatformKeysTheBucket(t *testing.T) {
	t.Parallel()

	connector := "172.18.0.5:4000"
	a := map[string]string{"CF-Connecting-IP": "203.0.113.1"}
	b := map[string]string{"CF-Connecting-IP": "203.0.113.2"}

	trustedKey := httpguard.IPKey("CF-Connecting-IP")
	trusted := httpguard.RateLimit(httpguard.LimitConfig{Limiter: bucket(t, 1), Key: trustedKey})(ok)
	if got := do(trusted, "gym", connector, a).Code; got != http.StatusOK {
		t.Fatalf("A first = %d", got)
	}
	if got := do(trusted, "gym", connector, b).Code; got != http.StatusOK {
		t.Errorf("B first = %d, want 200 (own bucket)", got)
	}
	if got := do(trusted, "gym", connector, a).Code; got != http.StatusTooManyRequests {
		t.Errorf("A second = %d, want 429", got)
	}

	// Untrusted, the header cannot be varied to dodge the limit.
	untrusted := httpguard.RateLimit(httpguard.LimitConfig{Limiter: bucket(t, 1), Key: httpguard.IPKey("")})(ok)
	do(untrusted, "gym", connector, a)
	if got := do(untrusted, "gym", connector, b).Code; got != http.StatusTooManyRequests {
		t.Errorf("spoofed header on an untrusted server = %d, want 429", got)
	}
}

func TestRateLimitKeylessRequestIsUnauthorized(t *testing.T) {
	t.Parallel()

	h := httpguard.RateLimit(httpguard.LimitConfig{
		Limiter: bucket(t, 5),
		Key:     func(*http.Request) (string, bool) { return "", false },
	})(ok)
	if got := do(h, "gym", "192.0.2.1:1", nil).Code; got != http.StatusUnauthorized {
		t.Errorf("no identity = %d, want 401", got)
	}
}

func TestRateLimitFailsOpen(t *testing.T) {
	t.Parallel()

	h := httpguard.RateLimit(httpguard.LimitConfig{Limiter: failingLimiter{}})(ok)
	if got := do(h, "gym", "192.0.2.1:1", nil).Code; got != http.StatusOK {
		t.Errorf("failing limiter = %d, want 200 (a guard, not an access control)", got)
	}
	noop := httpguard.RateLimit(httpguard.LimitConfig{})(ok)
	if got := do(noop, "gym", "192.0.2.1:1", nil).Code; got != http.StatusOK {
		t.Errorf("nil limiter = %d, want a no-op", got)
	}
}

func TestPerMinuteConfig(t *testing.T) {
	t.Parallel()

	got := httpguard.PerMinute{}.Config(120, 30)
	if got.Rate != 2 || got.Burst != 30 {
		t.Errorf("defaults = %+v, want rate 2/s burst 30", got)
	}
	got = httpguard.PerMinute{Rate: 60, Burst: 5}.Config(120, 30)
	if got.Rate != 1 || got.Burst != 5 {
		t.Errorf("explicit = %+v, want rate 1/s burst 5", got)
	}
}
