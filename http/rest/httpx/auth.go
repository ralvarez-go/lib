package httpx

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/ralvarezdev/restkit/problem"
)

const (
	bearerScheme    = "Bearer"
	bearerChallenge = "Bearer"
	bearerDetail    = "missing or invalid bearer token"
)

// RequireBearer returns middleware that admits a request only when its
// Authorization header is "Bearer <secret>". It is a service-to-service gate
// for a shared static secret, not user authentication.
//
// The comparison is constant-time over fixed-length digests, so neither the
// secret's content nor its length leaks through response time. An empty
// secret fails closed: every request is rejected, including one carrying an
// empty "Authorization: Bearer " header. A rejected request gets a 401
// problem+json response with a "WWW-Authenticate: Bearer" challenge.
//
// The auth-scheme is matched case-insensitively (RFC 9110) and any run of
// whitespace may separate it from the token. Only the first Authorization
// header is consulted; further ones are ignored.
func RequireBearer(secret string) func(http.Handler) http.Handler {
	want := sha256.Sum256([]byte(secret))

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := BearerToken(r.Header.Get("Authorization"))
			got := sha256.Sum256([]byte(token))
			if secret == "" || !ok || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
				w.Header().Set("WWW-Authenticate", bearerChallenge)
				WriteProblem(w, r, problem.FromStatus(http.StatusUnauthorized, bearerDetail))

				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// BearerToken extracts the credential from an Authorization header value of
// the form "<Bearer, any case> <token>". It reports false for any other shape.
// It is the single parser behind RequireBearer and the framework adapters, so
// the auth-scheme is matched case-insensitively in one place.
func BearerToken(header string) (string, bool) {
	fields := strings.Fields(header)
	if len(fields) != 2 || !strings.EqualFold(fields[0], bearerScheme) {
		return "", false
	}

	return fields[1], true
}
