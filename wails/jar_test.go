package wails

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func cookieHeader(t *testing.T, j *Jar, target string) string {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
	r.Header.Set("Cookie", "page=ignored")
	j.Attach(r)

	return r.Header.Get("Cookie")
}

func TestJarScopesCookiesByPath(t *testing.T) {
	t.Parallel()
	j := NewJar()
	j.Store([]*http.Cookie{
		//nolint:gosec // client-side jar test fixture
		{Name: "access", Value: "a", Path: "/"},
		//nolint:gosec // client-side jar test fixture
		{Name: "refresh", Value: "r", Path: "/v1/auth"},
	})

	tests := []struct{ target, want string }{
		{"/v1/me", "access=a"},
		{"/v1/auth/refresh", "refresh=r; access=a"},
		{"/v1/auth", "refresh=r; access=a"},
		{"/v1/authx", "access=a"},
		{"/", "access=a"},
	}
	for _, tt := range tests {
		if got := cookieHeader(t, j, tt.target); got != tt.want {
			t.Errorf("%s: Cookie = %q, want %q", tt.target, got, tt.want)
		}
	}
}

func TestJarRemovesOnNegativeMaxAge(t *testing.T) {
	t.Parallel()
	j := NewJar()
	j.Store([]*http.Cookie{{Name: "access", Value: "a", Path: "/"}}) //nolint:gosec // client-side jar test fixture
	j.Store([]*http.Cookie{{Name: "access", Path: "/", MaxAge: -1}}) //nolint:gosec // client-side jar test fixture

	if got := cookieHeader(t, j, "/x"); got != "" {
		t.Errorf("Cookie = %q, want none", got)
	}
	if j.Len() != 0 {
		t.Errorf("Len = %d, want 0", j.Len())
	}
}

func TestJarRemovesOnPastExpires(t *testing.T) {
	t.Parallel()
	j := NewJar()
	//nolint:gosec // client-side jar test fixture
	j.Store([]*http.Cookie{{Name: "a", Value: "1", Path: "/"}})
	//nolint:gosec // client-side jar test fixture
	j.Store([]*http.Cookie{{Name: "a", Path: "/", Expires: time.Now().Add(-time.Hour)}})

	if j.Len() != 0 {
		t.Errorf("Len = %d, want 0", j.Len())
	}
}

func TestJarExpiresCookies(t *testing.T) {
	t.Parallel()
	now := time.Now()
	j := NewJar()
	j.now = func() time.Time { return now }
	//nolint:gosec // client-side jar test fixture
	j.Store([]*http.Cookie{{Name: "a", Value: "1", Path: "/", MaxAge: 60}})

	if got := cookieHeader(t, j, "/x"); got != "a=1" {
		t.Fatalf("before expiry: Cookie = %q", got)
	}
	j.now = func() time.Time { return now.Add(61 * time.Second) }
	if got := cookieHeader(t, j, "/x"); got != "" {
		t.Errorf("after expiry: Cookie = %q, want none", got)
	}
	if j.Len() != 0 {
		t.Errorf("expired cookie was not dropped, Len = %d", j.Len())
	}
}

func TestJarClear(t *testing.T) {
	t.Parallel()
	j := NewJar()
	j.Store([]*http.Cookie{{Name: "a", Value: "1"}}) //nolint:gosec // client-side jar test fixture
	j.Clear()

	if j.Len() != 0 {
		t.Errorf("Len = %d, want 0", j.Len())
	}
}
