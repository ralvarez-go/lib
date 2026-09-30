package httpx

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/ralvarezdev/restkit/problem"
)

const (
	bearerPrefix    = "Bearer "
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
func RequireBearer(secret string) func(http.Handler) http.Handler {
	want := sha256.Sum256([]byte(secret))

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), bearerPrefix)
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
