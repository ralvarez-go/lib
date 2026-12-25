// Package openbao is a secrets.Store over OpenBao's (and Vault's) HTTP API: KV v2 for the values,
// AppRole for the login. It speaks the API with net/http, so it adds no dependency.
//
// The role-id and secret-id are read from files on every login, so a rotated secret-id is picked
// up without a restart. A token is renewed by logging in again shortly before it expires, and once
// more if the server answers 403 (revoked early).
package openbao

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"go.ralva.dev/lib/secrets"
)

const (
	defaultMount   = "secret"
	defaultTimeout = 10 * time.Second
	valueKey       = "value"
	// renewFraction is how much of a token's lifetime passes before the store logs in again.
	renewFraction = 0.8
	// maxBody caps what is read from a response: a secret is small, and an error page is smaller.
	maxBody = 1 << 20
	// maxIdleConns and idleConnTimeout raise per-host reuse above DefaultTransport's 2/host cap.
	maxIdleConns    = 100
	idleConnTimeout = 90 * time.Second
)

// Config configures a Store.
type Config struct {
	// HTTPClient, when set, replaces the default client (the caller owns TLS, proxies and timeouts).
	HTTPClient *http.Client
	// Now is the clock; time.Now when nil. It exists for tests.
	Now func() time.Time
	// Address is the server's base URL, such as "http://openbao:8200".
	Address string
	// RoleIDFile and SecretIDFile are paths to the files holding the AppRole credentials.
	RoleIDFile   string
	SecretIDFile string
	// Mount is the KV v2 mount; "secret" when empty.
	Mount string
	// Prefix is put in front of every name, such as "notifier", so a service's policy can be one
	// path. Empty means names are used as they are.
	Prefix string
}

// Store is a secrets.Store over OpenBao KV v2. It is safe for concurrent use.
type Store struct {
	expires time.Time
	client  *http.Client
	now     func() time.Time
	base    *url.URL
	token   string
	cfg     Config
	mu      sync.Mutex
}

var _ secrets.Store = (*Store)(nil)

// New returns a Store. It does not contact the server: the first call logs in.
func New(cfg Config) (*Store, error) {
	base, err := url.Parse(strings.TrimRight(cfg.Address, "/"))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("openbao: address %q is not a URL", cfg.Address)
	}
	if cfg.RoleIDFile == "" || cfg.SecretIDFile == "" {
		return nil, errors.New("openbao: RoleIDFile and SecretIDFile are required")
	}
	if cfg.Mount == "" {
		cfg.Mount = defaultMount
	}
	cfg.Prefix = strings.Trim(cfg.Prefix, "/")
	client := cfg.HTTPClient
	if client == nil {
		transport := &http.Transport{}
		if base, ok := http.DefaultTransport.(*http.Transport); ok {
			transport = base.Clone()
		}
		transport.MaxIdleConns = maxIdleConns
		transport.MaxIdleConnsPerHost = maxIdleConns
		transport.IdleConnTimeout = idleConnTimeout
		client = &http.Client{Transport: transport, Timeout: defaultTimeout}
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}

	return &Store{cfg: cfg, base: base, client: client, now: now}, nil
}

// Put stores value under name.
func (s *Store) Put(ctx context.Context, name string, value []byte) error {
	path, err := s.dataPath(name)
	if err != nil {
		return err
	}
	body := map[string]any{"data": map[string]string{valueKey: base64.StdEncoding.EncodeToString(value)}}
	if _, status, err := s.call(ctx, http.MethodPost, path, body); err != nil {
		return err
	} else if status/100 != 2 {
		return s.statusError(status)
	}

	return nil
}

// Get returns the value stored under name.
func (s *Store) Get(ctx context.Context, name string) ([]byte, error) {
	path, err := s.dataPath(name)
	if err != nil {
		return nil, err
	}
	raw, status, err := s.call(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	switch {
	case status == http.StatusNotFound:
		return nil, fmt.Errorf("%w: %q", secrets.ErrNotFound, name)
	case status/100 != 2:
		return nil, s.statusError(status)
	}

	var out struct {
		Data struct {
			Data map[string]string `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("openbao: decode %q: %w", name, err)
	}
	encoded, ok := out.Data.Data[valueKey]
	if !ok {
		return nil, fmt.Errorf("%w: %q has no value", secrets.ErrNotFound, name)
	}
	value, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("openbao: %q is not a value this store wrote: %w", name, err)
	}

	return value, nil
}

// Delete removes the value stored under name. It is a soft delete of the latest version, so an
// operator can still undelete it; the policy needs the delete capability on the data path.
func (s *Store) Delete(ctx context.Context, name string) error {
	path, err := s.dataPath(name)
	if err != nil {
		return err
	}
	_, status, err := s.call(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	if status/100 != 2 && status != http.StatusNotFound {
		return s.statusError(status)
	}

	return nil
}

// dataPath maps a name to the KV v2 data endpoint.
func (s *Store) dataPath(name string) (string, error) {
	if !secrets.ValidName(name) {
		return "", fmt.Errorf("%w: %q", secrets.ErrInvalidName, name)
	}
	full := name
	if s.cfg.Prefix != "" {
		full = s.cfg.Prefix + "/" + name
	}

	return "/v1/" + s.cfg.Mount + "/data/" + full, nil
}

// statusError maps an unexpected status to the contract's errors. It never carries a response body.
func (s *Store) statusError(status int) error {
	switch status {
	case http.StatusForbidden, http.StatusUnauthorized:
		return fmt.Errorf("%w: the server refused the token (HTTP %d)", secrets.ErrUnavailable, status)
	case http.StatusServiceUnavailable:
		return fmt.Errorf("%w: the server is sealed or not ready", secrets.ErrUnavailable)
	default:
		return fmt.Errorf("openbao: unexpected HTTP %d", status)
	}
}

// call sends one authenticated request, logging in first when there is no usable token and once
// more when the server answers 403 to a token it should still accept.
func (s *Store) call(ctx context.Context, method, path string, body any) (raw []byte, status int, err error) {
	token, err := s.currentToken(ctx, false)
	if err != nil {
		return nil, 0, err
	}
	raw, status, err = s.send(ctx, method, path, token, body)
	if err != nil {
		return nil, 0, err
	}
	if status != http.StatusForbidden {
		return raw, status, nil
	}

	if token, err = s.currentToken(ctx, true); err != nil {
		return nil, 0, err
	}

	return s.send(ctx, method, path, token, body)
}

// currentToken returns a token that is not about to expire, logging in when it must.
func (s *Store) currentToken(ctx context.Context, force bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !force && s.token != "" && s.now().Before(s.expires) {
		return s.token, nil
	}

	roleID, err := readCredential(s.cfg.RoleIDFile)
	if err != nil {
		return "", err
	}
	secretID, err := readCredential(s.cfg.SecretIDFile)
	if err != nil {
		return "", err
	}
	raw, status, err := s.send(ctx, http.MethodPost, "/v1/auth/approle/login", "",
		map[string]string{"role_id": roleID, "secret_id": secretID})
	if err != nil {
		return "", err
	}
	if status/100 != 2 {
		return "", fmt.Errorf("%w: AppRole login refused (HTTP %d)", secrets.ErrUnavailable, status)
	}

	var out struct {
		Auth struct {
			ClientToken   string `json:"client_token"`
			LeaseDuration int    `json:"lease_duration"`
		} `json:"auth"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Auth.ClientToken == "" {
		return "", fmt.Errorf("%w: AppRole login returned no token", secrets.ErrUnavailable)
	}
	lease := time.Duration(out.Auth.LeaseDuration) * time.Second
	s.token = out.Auth.ClientToken
	s.expires = s.now().Add(time.Duration(float64(lease) * renewFraction))

	return s.token, nil
}

// send performs one HTTP exchange. A transport failure is ErrUnavailable.
func (s *Store) send(ctx context.Context, method, path, token string, body any) (raw []byte, status int, err error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, 0, fmt.Errorf("openbao: encode request: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.base.JoinPath(path).String(), reader)
	if err != nil {
		return nil, 0, fmt.Errorf("openbao: build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("X-Vault-Token", token)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %w", secrets.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	raw, err = io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, 0, fmt.Errorf("%w: read response: %w", secrets.ErrUnavailable, err)
	}

	return raw, resp.StatusCode, nil
}

// readCredential reads one AppRole credential file, trimmed.
func readCredential(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("%w: read credential: %w", secrets.ErrUnavailable, err)
	}
	value := strings.TrimSpace(string(raw))
	if value == "" {
		return "", fmt.Errorf("%w: credential file %s is empty", secrets.ErrUnavailable, path)
	}

	return value, nil
}
