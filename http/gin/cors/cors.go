package cors

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	ginlib "go.ralva.dev/lib/http/gin"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/http/nethttp"
	"go.ralva.dev/lib/http/rest/problem"
)

const (
	headerOrigin        = "Origin"
	headerVary          = "Vary"
	headerAuthorization = "Authorization"

	// originWildcard allows any origin. It is refused together with credentials.
	originWildcard = "*"

	// defaultCORSMaxAge is how long a browser may cache a preflight answer.
	// Chromium caps the value at two hours, so a larger default buys nothing.
	defaultCORSMaxAge = 2 * time.Hour

	msgOriginNotAllowed = "the request origin is not allowed"
)

// ErrConfig is returned, wrapped, when a CORS or RequireOrigin
// configuration is unsafe or malformed. It is a startup error: the service
// should not boot with it.
var ErrConfig = errors.New("gin: invalid CORS config")

// Config configures CORS. Origins are exact matches: a scheme, a host and
// an optional port, with no path.
type Config struct {
	// AllowOrigins lists the origins allowed to call the API, such as
	// "https://app.example.com". Entries are trimmed, lowercased and stripped
	// of a trailing slash, and blanks are skipped. At least one is required:
	// an empty list is an error, never "allow everyone". "*" allows any origin
	// but must be the only entry and cannot be combined with AllowCredentials
	// or the Authorization header.
	AllowOrigins []string
	// AllowMethods are the methods a preflight may ask for. Nil means GET,
	// HEAD, POST, PUT, PATCH, DELETE and OPTIONS.
	AllowMethods []string
	// AllowHeaders are the request headers a preflight may ask for. Nil means
	// Authorization, Content-Type, Accept and Idempotency-Key (omitting
	// Authorization when AllowOrigins is "*").
	AllowHeaders []string
	// ExposeHeaders are the response headers browser scripts may read. Nil
	// means X-Request-Id, Retry-After and Idempotency-Replayed.
	ExposeHeaders []string
	// AllowCredentials sends Access-Control-Allow-Credentials: true, for
	// cookie-authenticated APIs. It requires an explicit origin list.
	AllowCredentials bool
	// MaxAge is how long a browser may cache a preflight answer. Zero means two
	// hours.
	MaxAge time.Duration
}

// New returns a middleware that answers preflights and adds the
// Access-Control headers to actual responses, using gin-contrib/cors for the
// protocol and validating the configuration first so an unsafe one is refused
// instead of panicking or quietly letting every site in.
//
// A request from an origin outside the list gets a 403 with no body. A request
// with no Origin header is not a New request and passes through untouched.
// Vary: Origin is always set, including on the 403 and on requests without an
// Origin, so a shared cache cannot serve one origin's answer to another.
//
// Install New before any middleware that sets Vary: the preflight and actual
// response paths of gin-contrib/cors replace the header's earlier values.
func New(cfg Config) (gin.HandlerFunc, error) {
	origins, wildcard, err := normalizeOrigins(cfg.AllowOrigins)
	if err != nil {
		return nil, err
	}
	if wildcard && cfg.AllowCredentials {
		return nil, fmt.Errorf(
			"%w: %q cannot be combined with AllowCredentials; list the allowed origins explicitly",
			ErrConfig, originWildcard,
		)
	}
	if wildcard && hasHeader(cfg.AllowHeaders, headerAuthorization) {
		return nil, fmt.Errorf(
			"%w: %q cannot be combined with %s header; list the allowed origins explicitly",
			ErrConfig, originWildcard, headerAuthorization,
		)
	}

	c := cors.Config{
		AllowMethods:     cfg.AllowMethods,
		AllowHeaders:     cfg.AllowHeaders,
		ExposeHeaders:    cfg.ExposeHeaders,
		AllowCredentials: cfg.AllowCredentials,
		MaxAge:           cfg.MaxAge,
	}
	if c.AllowMethods == nil {
		c.AllowMethods = []string{
			http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
			http.MethodPatch, http.MethodDelete, http.MethodOptions,
		}
	}
	if c.AllowHeaders == nil {
		if wildcard {
			c.AllowHeaders = []string{ginlib.HeaderContentType, "Accept", ginlib.DefaultIdempotencyHeader}
		} else {
			c.AllowHeaders = []string{headerAuthorization, ginlib.HeaderContentType, "Accept", ginlib.DefaultIdempotencyHeader}
		}
	}
	if c.ExposeHeaders == nil {
		c.ExposeHeaders = []string{nethttp.RequestIDHeader, ginlib.HeaderRetryAfter, ginlib.HeaderIdempotencyReplayed}
	}
	if c.MaxAge <= 0 {
		c.MaxAge = defaultCORSMaxAge
	}
	if wildcard {
		c.AllowAllOrigins = true
	} else {
		c.AllowOrigins = origins
	}

	handler := cors.New(c)

	return func(ctx *gin.Context) {
		if !wildcard {
			ctx.Writer.Header().Add(headerVary, headerOrigin)
		}
		handler(ctx)
	}, nil
}

// RequireOrigin returns a middleware that rejects, with a 403 problem, any
// request whose Origin header is missing or not in origins. It guards
// cookie-authenticated APIs against cross-site request forgery, on top of what
// CORS does for browsers.
//
// It also rejects requests that carry no Origin at all, which includes
// non-browser clients and same-origin GETs from browsers that omit the header
// there, so use it only where every caller is a browser page of the listed
// origins. origins follow the same rules as CORSConfig.AllowOrigins except
// that "*" is an error here: this check has no meaning without a list.
func RequireOrigin(origins []string) (gin.HandlerFunc, error) {
	list, wildcard, err := normalizeOrigins(origins)
	if err != nil {
		return nil, err
	}
	if wildcard {
		return nil, fmt.Errorf("%w: RequireOrigin needs an explicit origin list, not %q", ErrConfig, originWildcard)
	}
	allowed := make(map[string]struct{}, len(list))
	for _, o := range list {
		allowed[o] = struct{}{}
	}

	return func(c *gin.Context) {
		c.Writer.Header().Add(headerVary, headerOrigin)
		if _, ok := allowed[strings.ToLower(c.GetHeader(headerOrigin))]; !ok {
			ginlib.AbortProblem(c, problem.FromStatus(http.StatusForbidden, msgOriginNotAllowed))

			return
		}
		c.Next()
	}, nil
}

// normalizeOrigins trims, lowercases and de-duplicates origins, drops blanks
// and checks each is a bare http(s) origin. wildcard reports a lone "*".
func normalizeOrigins(raw []string) (origins []string, wildcard bool, err error) {
	seen := make(map[string]struct{}, len(raw))
	for _, o := range raw {
		o = strings.ToLower(strings.TrimRight(strings.TrimSpace(o), "/"))
		if o == "" {
			continue
		}
		if _, dup := seen[o]; dup {
			continue
		}
		seen[o] = struct{}{}
		origins = append(origins, o)
	}

	if len(origins) == 0 {
		return nil, false, fmt.Errorf("%w: no allowed origins configured", ErrConfig)
	}
	if slices.Contains(origins, originWildcard) {
		if len(origins) > 1 {
			return nil, false, fmt.Errorf("%w: %q must be the only origin", ErrConfig, originWildcard)
		}

		return nil, true, nil
	}
	for _, o := range origins {
		if err := checkOrigin(o); err != nil {
			return nil, false, err
		}
	}

	return origins, false, nil
}

// hasHeader reports whether headers contains target (case-insensitive).
func hasHeader(headers []string, target string) bool {
	return slices.ContainsFunc(headers, func(h string) bool {
		return strings.EqualFold(strings.TrimSpace(h), target)
	})
}

// checkOrigin accepts scheme://host[:port] for http and https and nothing else.
func checkOrigin(o string) error {
	u, err := url.Parse(o)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.Contains(o, originWildcard) {
		return fmt.Errorf("%w: %q is not an origin (want http(s)://host[:port], no path or wildcard)", ErrConfig, o)
	}

	return nil
}
