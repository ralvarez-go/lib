package mcpserver_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"

	"go.ralva.dev/lib/mcpserver"
)

func jwtWithClaims(claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ML-DSA-65","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)

	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

func TestPopulateJWTClaims(t *testing.T) {
	t.Parallel()

	token := jwtWithClaims(map[string]any{
		"aud":   []string{"https://fi.example/mcp", "https://fi.example"},
		"exp":   1700000000,
		"scope": "openid offline_access",
	})
	info := &sdkauth.TokenInfo{UserID: "user-1"}

	mcpserver.PopulateJWTClaims(token, info)

	if got, ok := info.Extra[mcpserver.AudienceExtraKey].([]string); !ok || len(got) != 2 {
		t.Fatalf("audience extra = %#v, want two entries", info.Extra[mcpserver.AudienceExtraKey])
	}
	if info.Expiration.Unix() != 1700000000 {
		t.Errorf("expiration = %v", info.Expiration)
	}
	if len(info.Scopes) != 2 || info.Scopes[0] != "openid" || info.Scopes[1] != "offline_access" {
		t.Errorf("scopes = %v", info.Scopes)
	}
}

func TestPopulateJWTClaimsAcceptsStringAudienceAndIgnoresOpaqueTokens(t *testing.T) {
	t.Parallel()

	token := jwtWithClaims(map[string]any{"aud": "https://fi.example/mcp"})
	info := &sdkauth.TokenInfo{UserID: "user-1"}
	mcpserver.PopulateJWTClaims(token, info)
	got, ok := info.Extra[mcpserver.AudienceExtraKey].([]string)
	if !ok || len(got) != 1 || got[0] != "https://fi.example/mcp" {
		t.Errorf("audience extra = %#v", info.Extra[mcpserver.AudienceExtraKey])
	}

	opaque := &sdkauth.TokenInfo{UserID: "user-1"}
	mcpserver.PopulateJWTClaims("pat_opaque_token", opaque)
	if opaque.Extra != nil {
		t.Errorf("opaque token changed Extra = %#v", opaque.Extra)
	}
}

func TestAudienceVerifierAllowsOpaqueTokenWithoutAudience(t *testing.T) {
	t.Parallel()

	inner := func(_ context.Context, token string, _ *http.Request) (*sdkauth.TokenInfo, error) {
		return &sdkauth.TokenInfo{UserID: "user-1", Extra: map[string]any{"token": token}}, nil
	}
	verifier := mcpserver.AudienceVerifier("https://fi.example/mcp", inner)

	info, err := verifier(context.Background(), "pat_opaque_token", nil)
	if err != nil {
		t.Fatalf("opaque token rejected: %v", err)
	}
	if info.UserID != "user-1" {
		t.Errorf("UserID = %q", info.UserID)
	}

	if !mcpserver.IsJWT(jwtWithClaims(map[string]any{})) {
		t.Error("IsJWT rejected a three-segment token")
	}
	if mcpserver.IsJWT("pat_opaque_token") {
		t.Error("IsJWT accepted an opaque token")
	}
	if strings.Count(jwtWithClaims(map[string]any{}), ".") != 2 {
		t.Fatal("test helper did not build a three-segment token")
	}
}
