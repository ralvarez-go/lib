package ginkit

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit/problem"
)

const (
	headerAuthorization   = "Authorization"
	headerWWWAuthenticate = "WWW-Authenticate"
	bearerScheme          = "Bearer"
	msgBearerInvalid      = "missing or invalid bearer token"
)

// ErrEmptyBearerSecret is returned by RequireBearer when the configured
// secret is empty.
var ErrEmptyBearerSecret = errors.New("ginkit: bearer secret must not be empty")

// RequireBearer gates requests behind a shared secret presented as
// "Authorization: Bearer <secret>" (the scheme is matched case-insensitively).
// The comparison is constant-time (crypto/subtle) over SHA-256 digests, so
// neither the secret's content nor its length leaks through response time. A missing, malformed or
// wrong credential is answered with a 401 problem and a
// "WWW-Authenticate: Bearer" header; the request is aborted.
//
// An empty secret fails closed: RequireBearer returns ErrEmptyBearerSecret
// together with a disabled middleware that answers every request with 401, so
// a caller that ignores the error still cannot serve unauthenticated traffic,
// and an empty "Authorization: Bearer " header never matches.
func RequireBearer(secret string) (gin.HandlerFunc, error) {
	if secret == "" {
		//nolint:nilnil // deliberate: the handler is a fail-closed stand-in
		return denyBearer, ErrEmptyBearerSecret
	}
	want := sha256.Sum256([]byte(secret))

	return func(c *gin.Context) {
		token, ok := bearerToken(c.GetHeader(headerAuthorization))
		got := sha256.Sum256([]byte(token))
		if !ok || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			denyBearer(c)

			return
		}
		c.Next()
	}, nil
}

// denyBearer aborts with the 401 problem and WWW-Authenticate challenge.
func denyBearer(c *gin.Context) {
	c.Header(headerWWWAuthenticate, bearerScheme)
	AbortProblem(c, problem.FromStatus(http.StatusUnauthorized, msgBearerInvalid))
}

// bearerToken extracts the credential from an Authorization header value.
func bearerToken(header string) (string, bool) {
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, bearerScheme) {
		return "", false
	}

	return token, true
}
