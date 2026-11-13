package mcpserver

import (
	"context"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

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
