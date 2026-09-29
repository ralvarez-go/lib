package mcpkit

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const bearerPrefix = "Bearer "

// ErrEmptyAPIKey is returned by RequireAPIKey when the configured key is empty.
// An empty key must never be a valid credential, so it is a startup error.
var ErrEmptyAPIKey = errors.New("mcpkit: API key must not be empty")

// BearerToken returns the bearer token the tool call's HTTP request carried in
// its Authorization header, or "" when there is none, the header is not a
// bearer credential, or the call did not come over HTTP. A tool can take a
// capability token this way instead of as a JSON argument the model could see.
func BearerToken(req *mcp.CallToolRequest) string {
	if req == nil || req.Extra == nil {
		return ""
	}
	token, _ := bearerFrom(req.Extra.Header)

	return token
}

// RequireAPIKey gates next behind a shared secret sent as
// "Authorization: Bearer <apiKey>", for the MCP endpoint itself, so an
// unauthenticated caller cannot open a session to list tools. A missing,
// malformed or wrong credential gets 401 with a WWW-Authenticate: Bearer
// challenge. The comparison takes the same time whatever the input, including
// its length. It returns ErrEmptyAPIKey for an empty key.
func RequireAPIKey(apiKey string, next http.Handler) (http.Handler, error) {
	if apiKey == "" {
		return nil, ErrEmptyAPIKey
	}
	want := sha256.Sum256([]byte(apiKey))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerFrom(r.Header)
		got := sha256.Sum256([]byte(token))
		if !ok || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)

			return
		}
		next.ServeHTTP(w, r)
	}), nil
}

// bearerFrom extracts the token from an Authorization header. The scheme is
// case-insensitive (RFC 9110 section 11.1) and an empty token is not a token.
func bearerFrom(h http.Header) (string, bool) {
	v := h.Get("Authorization")
	if len(v) < len(bearerPrefix) || !strings.EqualFold(v[:len(bearerPrefix)], bearerPrefix) {
		return "", false
	}
	token := strings.TrimSpace(v[len(bearerPrefix):])

	return token, token != ""
}
