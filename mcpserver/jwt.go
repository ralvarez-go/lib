package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

// jwtSegmentCount is the three dot-separated parts of a JWT.
const jwtSegmentCount = 3

// jwtClaims are the claims copied from an already-verified OAuth 2.1 access
// token. The payload is decoded directly instead of through golang-jwt's
// ParseUnverified because ML-DSA-65 tokens use an algorithm golang-jwt does not
// register; the backend verification already proved the signature.
type jwtClaims struct {
	ExpiresAt *int64          `json:"exp"`
	Scope     string          `json:"scope"`
	Audience  json.RawMessage `json:"aud"`
}

// IsJWT reports whether token is a JWS/JWT compact serialization rather than an
// opaque token such as a personal access token.
func IsJWT(token string) bool {
	return strings.Count(token, ".") == jwtSegmentCount-1
}

// PopulateJWTClaims copies aud, exp and scope from an already-verified JWT
// access token onto info so RequireResourceAudience and RequireBearerToken can
// enforce RFC 8707 audience binding and expiration. Opaque tokens are left
// untouched.
func PopulateJWTClaims(token string, info *auth.TokenInfo) {
	if info == nil {
		return
	}
	claims, ok := decodeJWTClaims(token)
	if !ok {
		return
	}
	if info.Extra == nil {
		info.Extra = make(map[string]any)
	}
	if audience := claims.audienceList(); len(audience) > 0 {
		info.Extra[AudienceExtraKey] = audience
	}
	if claims.ExpiresAt != nil {
		info.Expiration = time.Unix(*claims.ExpiresAt, 0).UTC()
	}
	if claims.Scope != "" {
		info.Scopes = strings.Fields(claims.Scope)
	}
}

func decodeJWTClaims(token string) (jwtClaims, bool) {
	if !IsJWT(token) {
		return jwtClaims{}, false
	}
	parts := strings.Split(token, ".")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return jwtClaims{}, false
	}
	var claims jwtClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return jwtClaims{}, false
	}

	return claims, true
}

func (c jwtClaims) audienceList() []string {
	raw := strings.TrimSpace(string(c.Audience))
	if raw == "" || raw == "null" {
		return nil
	}
	var single string
	if err := json.Unmarshal(c.Audience, &single); err == nil {
		if single == "" {
			return nil
		}

		return []string{single}
	}
	var many []string
	if err := json.Unmarshal(c.Audience, &many); err == nil {
		return many
	}

	return nil
}

// AudienceVerifier enforces RFC 8707 resource binding on OAuth JWTs while
// leaving opaque personal access tokens usable on the same endpoint. An opaque
// token is checked only when the verifier attached an audience claim to
// TokenInfo.Extra under AudienceExtraKey.
func AudienceVerifier(resource string, inner auth.TokenVerifier) auth.TokenVerifier {
	if resource == "" {
		return inner
	}
	checked := RequireResourceAudience(resource, inner)

	return func(ctx context.Context, token string, req *http.Request) (*auth.TokenInfo, error) {
		if IsJWT(token) {
			return checked(ctx, token, req)
		}
		ti, err := inner(ctx, token, req)
		if err != nil {
			return nil, err
		}
		if ti != nil && ti.Extra != nil {
			if _, hasAud := ti.Extra[AudienceExtraKey]; hasAud {
				return RequireResourceAudience(
					resource,
					func(context.Context, string, *http.Request) (*auth.TokenInfo, error) {
						return ti, nil
					},
				)(ctx, token, req)
			}
		}

		return ti, nil
	}
}
