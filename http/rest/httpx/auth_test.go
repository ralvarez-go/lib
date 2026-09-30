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
		{"lowercase scheme", "s3cret", "bearer s3cret", true, http.StatusUnauthorized},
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
