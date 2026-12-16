package mcpserver

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

const staticTokenTTL = time.Hour

// AudienceExtraKey is the TokenInfo.Extra key carrying a token's audience
// claims (string or []string) for RequireResourceAudience.
const AudienceExtraKey = "aud"

// TokenCheck validates token against a backend (for example a GET /auth/me
// call) and returns the ID of the user it belongs to.
type TokenCheck func(ctx context.Context, token string) (userID string, err error)

// BackendVerifier returns an auth.TokenVerifier for servers that delegate
// authentication to a backend instead of re-implementing token
// hash/expiry/revocation checks. A failed check is wrapped with
// auth.ErrInvalidToken. The verified token is stashed in TokenInfo.Extra
// under extraKey so later backend calls can reuse it; see CallerToken.
func BackendVerifier(check TokenCheck, extraKey string) auth.TokenVerifier {
	return func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		userID, err := check(ctx, token)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", auth.ErrInvalidToken, err)
		}

		return &auth.TokenInfo{
			UserID: userID,
			Extra:  map[string]any{extraKey: token},
		}, nil
	}
}

// StaticTokenVerifier accepts a single static bearer token, for local
// development or single-caller setups, and maps it to userID. When
// resourceAudience is non-empty the token also carries that RFC 8707 audience
// claim so RequireResourceAudience can validate it. A missing expected token
// or a mismatch yields auth.ErrInvalidToken.
func StaticTokenVerifier(expectedToken, userID, resourceAudience string) auth.TokenVerifier {
	return func(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		if expectedToken == "" || subtle.ConstantTimeCompare([]byte(token), []byte(expectedToken)) != 1 {
			return nil, fmt.Errorf("%w: unknown token", auth.ErrInvalidToken)
		}
		extra := make(map[string]any)
		if resourceAudience != "" {
			extra[AudienceExtraKey] = []string{resourceAudience}
		}

		return &auth.TokenInfo{
			UserID:     userID,
			Expiration: time.Now().Add(staticTokenTTL),
			Extra:      extra,
		}, nil
	}
}

// CallerToken returns the token to authenticate a backend call with. When ctx
// carries verified token info (a request that went through
// auth.RequireBearerToken with BackendVerifier) the caller's own token stored
// under extraKey takes precedence; otherwise fallback is returned (for
// example a locally configured token in single-caller mode).
func CallerToken(ctx context.Context, extraKey, fallback string) string {
	if ti := auth.TokenInfoFromContext(ctx); ti != nil {
		if tok, ok := ti.Extra[extraKey].(string); ok && tok != "" {
			return tok
		}
	}

	return fallback
}

// RequireResourceAudience wraps inner so tokens whose AudienceExtraKey claim
// does not match resource (per RFC 8707 / oauthex.MatchesResource) are
// rejected with auth.ErrInvalidToken. An empty resource disables the check.
func RequireResourceAudience(resource string, inner auth.TokenVerifier) auth.TokenVerifier {
	if resource == "" {
		return inner
	}

	return func(ctx context.Context, token string, req *http.Request) (*auth.TokenInfo, error) {
		ti, err := inner(ctx, token, req)
		if err != nil {
			return nil, err
		}
		if ti == nil || !oauthex.MatchesResource(audienceClaims(ti.Extra), resource) {
			return nil, fmt.Errorf("%w: token audience does not match resource %q", auth.ErrInvalidToken, resource)
		}

		return ti, nil
	}
}

func audienceClaims(extra map[string]any) []string {
	if extra == nil {
		return nil
	}
	switch v := extra[AudienceExtraKey].(type) {
	case string:
		if v == "" {
			return nil
		}

		return []string{v}
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}

		return out
	default:
		return nil
	}
}
