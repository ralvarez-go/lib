package gin_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	ginlib "go.ralva.dev/lib/http/gin"
)

func bearerRequest(t *testing.T, secret, header string) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mw, _ := ginlib.RequireBearer(secret)
	reached := false
	r := gin.New()
	r.Use(mw)
	r.GET("/x", func(c *gin.Context) { reached = true; c.Status(http.StatusOK) })
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", http.NoBody)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec, reached
}

func TestRequireBearer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, secret, header string
		want                 int
	}{
		{"valid", "s3cret", "Bearer s3cret", http.StatusOK},
		{"scheme case-insensitive", "s3cret", "bearer s3cret", http.StatusOK},
		{"wrong", "s3cret", "Bearer nope", http.StatusUnauthorized},
		{"missing", "s3cret", "", http.StatusUnauthorized},
		{"other scheme", "s3cret", "Basic s3cret", http.StatusUnauthorized},
		{"no space", "s3cret", "Bearers3cret", http.StatusUnauthorized},
		{"empty secret, empty token", "", "Bearer ", http.StatusUnauthorized},
		{"empty secret, no header", "", "", http.StatusUnauthorized},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec, reached := bearerRequest(t, tc.secret, tc.header)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if reached != (tc.want == http.StatusOK) {
				t.Fatalf("handler reached = %v", reached)
			}
			if tc.want == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("WWW-Authenticate = %q", rec.Header().Get("WWW-Authenticate"))
			}
		})
	}
}

func TestRequireBearer_EmptySecretErrors(t *testing.T) {
	t.Parallel()
	mw, err := ginlib.RequireBearer("")
	if !errors.Is(err, ginlib.ErrEmptyBearerSecret) || mw == nil {
		t.Fatalf("got %v, mw nil = %v", err, mw == nil)
	}
}

func TestRequireBearer_LongAndShortTokensRejected(t *testing.T) {
	t.Parallel()
	for _, token := range []string{"s", "s3cre", "s3cret-and-much-longer-than-the-secret"} {
		if rec, reached := bearerRequest(t, "s3cret", "Bearer "+token); rec.Code != http.StatusUnauthorized || reached {
			t.Errorf("token %q: status = %d reached = %v", token, rec.Code, reached)
		}
	}
}
