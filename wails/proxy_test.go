package wails

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// api stands in for the remote API: login sets two cookies, anything else
// echoes what the shell sent.
func newAPI(t *testing.T) (*httptest.Server, *http.Request) {
	t.Helper()
	var last http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		last = *r.Clone(r.Context())
		if r.URL.Path == "/v1/auth/login" {
			http.SetCookie(
				w,
				&http.Cookie{
					Name:     "access",
					Value:    "tok",
					Path:     "/",
					Secure:   true,
					SameSite: http.SameSiteStrictMode,
					HttpOnly: true,
				},
			)
			http.SetCookie(
				w,
				&http.Cookie{
					Name:     "refresh",
					Value:    "ref",
					Path:     "/v1/auth",
					Secure:   true,
					SameSite: http.SameSiteStrictMode,
					HttpOnly: true,
				},
			)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	return srv, &last
}

func mustProxy(t *testing.T, target string) *Proxy {
	t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewProxy(ProxyConfig{Target: u})
	if err != nil {
		t.Fatal(err)
	}

	return p
}

func TestProxyKeepsCookiesAwayFromThePage(t *testing.T) {
	t.Parallel()
	srv, last := newAPI(t)
	p := mustProxy(t, srv.URL)

	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/auth/login", http.NoBody))
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("page saw Set-Cookie %v, want none", got)
	}
	if p.Jar().Len() != 2 {
		t.Fatalf("jar holds %d cookies, want 2", p.Jar().Len())
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/me", http.NoBody)
	req.Header.Set("Origin", "wails://wails")
	p.ServeHTTP(rec, req)
	if got := last.Header.Get("Cookie"); got != "access=tok" {
		t.Errorf("API got Cookie %q, want access only", got)
	}
	if got := last.Header.Get("Origin"); got != "" {
		t.Errorf("API got Origin %q, want none", got)
	}

	p.ServeHTTP(
		httptest.NewRecorder(),
		httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/auth/refresh", http.NoBody),
	)
	if got := last.Header.Get("Cookie"); got != "refresh=ref; access=tok" {
		t.Errorf("refresh call got Cookie %q, want both", got)
	}
}

func TestProxyRewritesHost(t *testing.T) {
	t.Parallel()
	srv, last := newAPI(t)
	p := mustProxy(t, srv.URL)
	p.ServeHTTP(
		httptest.NewRecorder(),
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://wails.localhost/v1/x", http.NoBody),
	)

	u, _ := url.Parse(srv.URL)
	if last.Host != u.Host {
		t.Errorf("API saw Host %q, want %q", last.Host, u.Host)
	}
}

func TestProxyReportsAnUnreachableAPI(t *testing.T) {
	t.Parallel()
	u := mustURL(t, "http://127.0.0.1:1")
	p, err := NewProxy(ProxyConfig{Target: u, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/me", http.NoBody))

	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rec.Code)
	}
}

func TestNewProxyRejectsABadTarget(t *testing.T) {
	t.Parallel()
	for _, target := range []*url.URL{nil, {}, {Host: "x"}, {Scheme: "http"}} {
		if _, err := NewProxy(ProxyConfig{Target: target}); err == nil {
			t.Errorf("target %v: want an error", target)
		}
	}
}
