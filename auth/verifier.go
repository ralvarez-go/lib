package auth

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"net/http"
	"time"

	iauth "go.ralva.dev/identity/v3/auth"
	"go.ralva.dev/identity/v3/auth/jwt"
)

// ErrNoKeySource is returned when the configuration names no key source.
var ErrNoKeySource = errors.New("auth: a pinned key set or a JWKS URL is required")

// ErrAmbiguousKeySource is returned when the configuration names both key
// sources. Pinning a key and trusting a fetched set are different trust
// decisions; a verifier does one or the other.
var ErrAmbiguousKeySource = errors.New("auth: set either Pinned or JWKSURL, not both")

// KeyConfig names where verification keys come from. Set exactly one of Pinned
// and JWKSURL.
//
//nolint:govet // fieldalignment counts a string as its full header, so its optimum is unreachable here
type KeyConfig struct {
	// Pinned is an offline key set, keyed by key id. It is the edge deployment:
	// no network call, no issuer availability, and a key rotation that is a
	// release rather than a refresh.
	Pinned map[string]ed25519.PublicKey

	// JWKSURL is the issuer's JSON Web Key Set endpoint. Keys are fetched once,
	// cached, and refreshed when the set becomes stale or a token names an
	// unknown key id.
	JWKSURL string

	// TTL is how long a fetched set is trusted before it is refreshed. Zero
	// means 10 minutes.
	TTL time.Duration

	// MinRefresh is the shortest gap between two fetches, so a stream of tokens
	// with unknown key ids cannot hammer the issuer. Zero means 30s.
	MinRefresh time.Duration

	// MaxStale is how long the cached set may keep verifying tokens after the
	// last successful fetch while refreshes are failing; past it the verifier
	// fails closed. Zero means 24 hours; negative disables the limit.
	MaxStale time.Duration

	// HTTPClient fetches the JWKS document. Nil means a client with a 5s
	// timeout. Ignored with Pinned.
	HTTPClient *http.Client
}

// Config configures a Verifier.
type Config struct {
	// Keys is required.
	Keys KeyConfig

	// Issuer is required on validation when non-empty.
	Issuer string

	// Audiences are required on validation when non-empty. A resource server
	// sets its own application code so a token minted for another application
	// is rejected.
	Audiences []string

	// Accept is the algorithm allow-list. Empty means EdDSA only, the
	// identity library's default. List every algorithm the issuer may use so
	// the verifier can advertise and enforce it in preflight.
	Accept []jwt.Algorithm

	// Leeway tolerates this much clock skew when checking exp and nbf.
	Leeway time.Duration

	// RequireApplication refuses a token without the application claims the
	// request is scoped to. Leave it off for a verifier that is not scoped to
	// one application.
	RequireApplication bool
}

// Claims is the verified claim set. It is the identity library's type, so a
// caller does not need to depend on that module to read a subject or a token
// id.
type Claims = iauth.Claims

// Verifier validates access tokens with public keys only.
type Verifier struct {
	verifier *jwt.Verifier
}

// NewVerifier builds a verifier over cfg.Keys. It makes no network call; a
// JWKS is fetched on the first validation.
func NewVerifier(cfg Config) (*Verifier, error) {
	keys, err := keySource(cfg.Keys)
	if err != nil {
		return nil, err
	}

	verifier, err := jwt.NewVerifier(jwt.VerifierConfig{
		Keys:               keys,
		Accept:             cfg.Accept,
		Issuer:             cfg.Issuer,
		Audience:           cfg.Audiences,
		RequireApplication: cfg.RequireApplication,
		Leeway:             cfg.Leeway,
	})
	if err != nil {
		return nil, fmt.Errorf("auth: verifier: %w", err)
	}

	return &Verifier{verifier: verifier}, nil
}

// Validate verifies raw and returns its claims. It rejects a wrong signature,
// an unknown key id, a wrong issuer or audience, and an expired token; it does
// not check revocation, which a local verifier cannot do.
func (v *Verifier) Validate(ctx context.Context, raw string) (Claims, error) {
	claims, err := v.verifier.ValidateAccess(ctx, raw)
	if err != nil {
		return Claims{}, fmt.Errorf("auth: validate token: %w", err)
	}

	return claims, nil
}

// RequiresApplication reports whether the verifier refuses a token without the
// application claims the request is scoped to.
func (v *Verifier) RequiresApplication() bool {
	return v.verifier.RequiresApplication()
}

// PreflightVerifier returns the underlying identity verifier so a consumer can
// mount jwt.PreflightHandler and advertise its accepted algorithms.
func (v *Verifier) PreflightVerifier() jwt.PreflightVerifier {
	return v.verifier
}

// keySource turns the configuration into the identity library's key source.
//
//nolint:ireturn // the identity verifier takes its own KeySource interface; the caller only forwards it
func keySource(cfg KeyConfig) (jwt.KeySource, error) {
	switch {
	case cfg.JWKSURL != "" && len(cfg.Pinned) > 0:
		return nil, ErrAmbiguousKeySource
	case cfg.JWKSURL != "":
		client, err := jwt.NewJWKSClient(jwt.JWKSClientConfig{
			HTTPClient: cfg.HTTPClient,
			URL:        cfg.JWKSURL,
			TTL:        cfg.TTL,
			MinRefresh: cfg.MinRefresh,
			MaxStale:   cfg.MaxStale,
		})
		if err != nil {
			return nil, fmt.Errorf("auth: jwks: %w", err)
		}

		return client, nil
	case len(cfg.Pinned) > 0:
		return jwt.StaticKeys(cfg.Pinned), nil
	default:
		return nil, ErrNoKeySource
	}
}
