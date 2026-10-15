package connectrpckit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// defaultTokenTimeout bounds one token request when no HTTP client is given.
	defaultTokenTimeout = 10 * time.Second
	// defaultExpiryMargin renews a token this long before it expires, so a call
	// never starts with a token that dies in flight.
	defaultExpiryMargin = 30 * time.Second
	// maxTokenResponseBytes bounds the token response a source will read.
	maxTokenResponseBytes = 1 << 16
)

// ErrTokenRequest is wrapped by every failure to obtain a token.
var ErrTokenRequest = errors.New("connectrpckit: token request failed")

// ClientCredentialsConfig configures a ClientCredentialsSource.
type ClientCredentialsConfig struct {
	// HTTPClient makes the token request. Nil means a client with a 10s timeout.
	HTTPClient *http.Client
	// Now supplies the clock; nil means time.Now.
	Now func() time.Time
	// TokenURL is the OAuth2 token endpoint.
	TokenURL string
	// ClientID and ClientSecret are the service account's credentials, sent as
	// HTTP Basic (RFC 6749 section 2.3.1).
	ClientID     string
	ClientSecret string
	// Scope is the optional space-separated scope to request.
	Scope string
	// ExpiryMargin renews the token this long before it expires. Zero means 30s.
	ExpiryMargin time.Duration
}

// ClientCredentialsSource fetches an access token with the OAuth2
// client_credentials grant and caches it until just before it expires, so a
// service calls another with a fresh token without a request per call. It is
// safe for concurrent use: concurrent callers share one in-flight refresh.
type ClientCredentialsSource struct {
	expires time.Time
	now     func() time.Time
	client  *http.Client
	token   string
	cfg     ClientCredentialsConfig
	margin  time.Duration
	mu      sync.Mutex
}

// NewClientCredentialsSource validates cfg and returns the source.
func NewClientCredentialsSource(cfg ClientCredentialsConfig) (*ClientCredentialsSource, error) {
	if cfg.TokenURL == "" || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, fmt.Errorf("%w: token URL, client id and client secret are required", ErrTokenRequest)
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultTokenTimeout} //nolint:exhaustruct // only the timeout matters
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	margin := cfg.ExpiryMargin
	if margin <= 0 {
		margin = defaultExpiryMargin
	}

	return &ClientCredentialsSource{cfg: cfg, client: client, now: now, margin: margin}, nil
}

// Token returns a live access token, requesting a new one when the cached one is
// missing or about to expire.
func (s *ClientCredentialsSource) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.token != "" && s.now().Before(s.expires) {
		return s.token, nil
	}

	token, lifetime, err := s.fetch(ctx)
	if err != nil {
		return "", err
	}

	s.token = token
	s.expires = s.now().Add(lifetime - s.margin)

	return token, nil
}

// Bearer is Token in the shape ClientConfig.Bearer wants. A failure yields an
// empty token, which adds no header, so the call is answered Unauthenticated
// instead of panicking; the cause is available from Token.
func (s *ClientCredentialsSource) Bearer(ctx context.Context) string {
	token, err := s.Token(ctx)
	if err != nil {
		return ""
	}

	return token
}

// tokenResponse is the RFC 6749 section 5.1 success body.
type tokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

// fetch requests one token.
func (s *ClientCredentialsSource) fetch(ctx context.Context) (string, time.Duration, error) {
	form := url.Values{"grant_type": {"client_credentials"}}
	if s.cfg.Scope != "" {
		form.Set("scope", s.cfg.Scope)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, fmt.Errorf("%w: build request: %w", ErrTokenRequest, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(s.cfg.ClientID), url.QueryEscape(s.cfg.ClientSecret))

	resp, err := s.client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("%w: %w", ErrTokenRequest, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenResponseBytes))
	if err != nil {
		return "", 0, fmt.Errorf("%w: read response: %w", ErrTokenRequest, err)
	}
	if resp.StatusCode != http.StatusOK {
		// The body is deliberately not echoed: an error page may carry anything.
		return "", 0, fmt.Errorf("%w: status %d", ErrTokenRequest, resp.StatusCode)
	}

	var parsed tokenResponse
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.AccessToken == "" {
		return "", 0, fmt.Errorf("%w: malformed response", ErrTokenRequest)
	}
	if parsed.ExpiresIn <= 0 {
		return "", 0, fmt.Errorf("%w: response has no lifetime", ErrTokenRequest)
	}

	return parsed.AccessToken, time.Duration(parsed.ExpiresIn) * time.Second, nil
}
