package sections

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// The RPC wire protocols a client section may name; empty means gRPC.
const (
	// ProtocolGRPC is the native gRPC transport.
	ProtocolGRPC = "grpc"
	// ProtocolConnect is Connect over HTTP, which also works over HTTP/1.1.
	ProtocolConnect = "connect"
)

// Identity configures the identity service client: accounts, sessions, 2FA,
// passkeys and the mail the service sends live there.
type Identity struct {
	URL               string `mapstructure:"url"`
	GRPCURL           string `mapstructure:"grpc_url"`
	Protocol          string `mapstructure:"protocol"`
	TokenURL          string `mapstructure:"token_url"`
	ClientID          string `mapstructure:"client_id"`
	ClientSecret      string `mapstructure:"client_secret"`
	Audience          string `mapstructure:"audience"`
	ApplicationID     string `mapstructure:"application_id"`
	AcceptAlgorithms  string `mapstructure:"accept_algorithms"`
	RevocationDSN     string `mapstructure:"revocation_dsn"`
	RemoteValidation  bool   `mapstructure:"remote_validation"`
	AllowInsecureHTTP bool   `mapstructure:"allow_insecure_http"`
}

// WithDefaults trims the application id and fills the audience with the
// application code when it is unset.
func (c Identity) WithDefaults(application string) Identity {
	if c.Audience == "" {
		c.Audience = application
	}
	c.ApplicationID = strings.TrimSpace(c.ApplicationID)

	return c
}

// EffectiveTokenURL returns the configured token endpoint, or derives
// `<URL>/oauth/token` when TokenURL is empty and URL is set.
func (c Identity) EffectiveTokenURL() string {
	if trimmed := strings.TrimSpace(c.TokenURL); trimmed != "" {
		return trimmed
	}
	if base := strings.TrimRight(strings.TrimSpace(c.URL), "/"); base != "" {
		return base + "/oauth/token"
	}

	return ""
}

// Validate checks that the connection settings are complete.
func (c Identity) Validate() error {
	var errs []error
	if err := validateHTTPURL("identity.url", c.URL); err != nil {
		errs = append(errs, err)
	}
	if c.TokenURL != "" {
		if err := validateHTTPURL("identity.token_url", c.TokenURL); err != nil {
			errs = append(errs, err)
		}
	}
	if c.GRPCURL != "" {
		if err := validateHTTPURL("identity.grpc_url", c.GRPCURL); err != nil {
			errs = append(errs, err)
		}
	}
	if err := validateProtocol("identity.protocol", c.Protocol); err != nil {
		errs = append(errs, err)
	}
	if c.ClientID == "" {
		errs = append(errs, errors.New("identity.client_id is required"))
	}
	if c.ClientSecret == "" {
		errs = append(errs, errors.New("identity.client_secret is required"))
	}

	return errors.Join(errs...)
}

// validateHTTPURL checks that raw is an absolute http(s) URL.
func validateHTTPURL(key, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%s is required", key)
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s must be an absolute http(s) URL", key)
	}

	return nil
}

// validateProtocol checks an RPC protocol setting.
func validateProtocol(key, value string) error {
	switch value {
	case "", ProtocolGRPC, ProtocolConnect:
		return nil
	}

	return fmt.Errorf("%s must be %q or %q, got %q", key, ProtocolGRPC, ProtocolConnect, value)
}
