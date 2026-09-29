package mcpkit_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ralvarezdev/mcpkit"
)

func TestBearerToken(t *testing.T) {
	t.Parallel()

	call := func(authz string) *mcp.CallToolRequest {
		h := http.Header{}
		if authz != "" {
			h.Set("Authorization", authz)
		}

		return &mcp.CallToolRequest{Extra: &mcp.RequestExtra{Header: h}}
	}
	tests := []struct {
		name string
		req  *mcp.CallToolRequest
		want string
	}{
		{"nil request", nil, ""},
		{"no HTTP extra (stdio)", &mcp.CallToolRequest{}, ""},
		{"no header", call(""), ""},
		{"bearer", call("Bearer abc"), "abc"},
		{"scheme is case-insensitive", call("bearer abc"), "abc"},
		{"other scheme", call("Basic abc"), ""},
		{"empty token", call("Bearer "), ""},
		{"prefix only", call("Bear"), ""},
	}
	for _, tc := range tests {
		if got := mcpkit.BearerToken(tc.req); got != tc.want {
			t.Errorf("%s: BearerToken = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRequireAPIKey_refusesAnEmptyKey(t *testing.T) {
	t.Parallel()

	if _, err := mcpkit.RequireAPIKey("", http.NotFoundHandler()); !errors.Is(err, mcpkit.ErrEmptyAPIKey) {
		t.Fatalf("err = %v, want ErrEmptyAPIKey", err)
	}
}

func TestRequireAPIKey(t *testing.T) {
	t.Parallel()

	reached := false
	h, err := mcpkit.RequireAPIKey("s3cret", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	}))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, authz string
		want        int
	}{
		{"correct key", "Bearer s3cret", http.StatusOK},
		{"scheme is case-insensitive", "bearer s3cret", http.StatusOK},
		{"no header", "", http.StatusUnauthorized},
		{"wrong key", "Bearer wrong", http.StatusUnauthorized},
		{"shorter key that is a prefix", "Bearer s3c", http.StatusUnauthorized},
		{"longer key that starts with it", "Bearer s3cret-and-more", http.StatusUnauthorized},
		{"empty bearer", "Bearer ", http.StatusUnauthorized},
		{"wrong scheme", "Basic s3cret", http.StatusUnauthorized},
		{"key without a scheme", "s3cret", http.StatusUnauthorized},
	}
	for _, tc := range tests {
		reached = false
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", http.NoBody)
		if tc.authz != "" {
			req.Header.Set("Authorization", tc.authz)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		if w.Code != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, w.Code, tc.want)
		}
		if reached != (tc.want == http.StatusOK) {
			t.Errorf("%s: next reached = %v", tc.name, reached)
		}
		if tc.want == http.StatusUnauthorized && w.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("%s: WWW-Authenticate = %q", tc.name, w.Header().Get("WWW-Authenticate"))
		}
	}
}
