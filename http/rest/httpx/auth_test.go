package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ralvarezdev/restkit/httpx"
	"github.com/ralvarezdev/restkit/problem"
)

func TestRequireBearer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		secret string
		header string
		set    bool
		want   int
	}{
		{"valid", "s3cret", "Bearer s3cret", true, http.StatusNoContent},
		{"wrong token", "s3cret", "Bearer nope", true, http.StatusUnauthorized},
		{"prefix of secret", "s3cret", "Bearer s3c", true, http.StatusUnauthorized},
		{"missing header", "s3cret", "", false, http.StatusUnauthorized},
		{"wrong scheme", "s3cret", "Basic s3cret", true, http.StatusUnauthorized},
		{"lowercase scheme", "s3cret", "bearer s3cret", true, http.StatusNoContent},
		{"uppercase scheme", "s3cret", "BEARER s3cret", true, http.StatusNoContent},
		{"tab separator", "s3cret", "Bearer\ts3cret", true, http.StatusNoContent},
		{"extra spaces", "s3cret", "Bearer   s3cret ", true, http.StatusNoContent},
		{"scheme only", "s3cret", "Bearer", true, http.StatusUnauthorized},
		{"token with extra field", "s3cret", "Bearer s3cret x", true, http.StatusUnauthorized},
		{"lowercase wrong token", "s3cret", "bearer nope", true, http.StatusUnauthorized},
		{"empty secret lowercase empty", "", "bearer ", true, http.StatusUnauthorized},
		{"empty secret empty token", "", "Bearer ", true, http.StatusUnauthorized},
		{"empty secret no header", "", "", false, http.StatusUnauthorized},
		{"empty secret with token", "", "Bearer x", true, http.StatusUnauthorized},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			called := false
			h := httpx.RequireBearer(tc.secret)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody)
			if tc.set {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if called != (tc.want == http.StatusNoContent) {
				t.Fatalf("next called = %v", called)
			}
			if tc.want != http.StatusUnauthorized {
				return
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("WWW-Authenticate = %q", got)
			}
			if got := rec.Header().Get("Content-Type"); got != problem.ContentType {
				t.Errorf("Content-Type = %q", got)
			}
			if p := decode(t, rec); p.Status != http.StatusUnauthorized {
				t.Errorf("problem status = %d", p.Status)
			}
		})
	}
}

func TestRequireBearerFirstHeaderOnly(t *testing.T) {
	t.Parallel()
	h := httpx.RequireBearer("s3cret")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tc := range []struct {
		name  string
		first string
		other string
		want  int
	}{
		{"valid first", "Bearer s3cret", "Bearer nope", http.StatusNoContent},
		{"invalid first", "Bearer nope", "Bearer s3cret", http.StatusUnauthorized},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody)
		req.Header.Add("Authorization", tc.first)
		req.Header.Add("Authorization", tc.other)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}

func TestBearerToken(t *testing.T) {
	t.Parallel()

	cases := []struct {
		header string
		token  string
		ok     bool
	}{
		{"Bearer abc", "abc", true},
		{"bearer abc", "abc", true},   // scheme case-insensitive
		{"BEARER  abc", "abc", true},  // any run of whitespace
		{"Basic abc", "", false},      // wrong scheme
		{"Bearer", "", false},         // no credential
		{"Bearer abc def", "", false}, // more than one token field
		{"", "", false},
	}
	for _, c := range cases {
		token, ok := httpx.BearerToken(c.header)
		if token != c.token || ok != c.ok {
			t.Errorf("BearerToken(%q) = (%q,%v), want (%q,%v)", c.header, token, ok, c.token, c.ok)
		}
	}
}
