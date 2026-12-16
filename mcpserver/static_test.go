package mcpserver_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"go.ralva.dev/lib/mcpserver"
)

func TestStaticTokenVerifier(t *testing.T) {
	t.Parallel()

	verifier := mcpserver.StaticTokenVerifier("secret", "owner", "https://docket.example/mcp")
	info, err := verifier(context.Background(), "secret", &http.Request{Header: make(http.Header)})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if info.UserID != "owner" || info.Expiration.IsZero() {
		t.Fatalf("info = %+v", info)
	}
	audiences, ok := info.Extra[mcpserver.AudienceExtraKey].([]string)
	if !ok || len(audiences) != 1 || audiences[0] != "https://docket.example/mcp" {
		t.Fatalf("audience extra = %#v", info.Extra[mcpserver.AudienceExtraKey])
	}

	for _, token := range []string{"", "wrong"} {
		if _, err := verifier(context.Background(), token, &http.Request{Header: make(http.Header)}); !errors.Is(err, auth.ErrInvalidToken) {
			t.Fatalf("token %q err = %v, want ErrInvalidToken", token, err)
		}
	}
}
