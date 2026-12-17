package sections

import (
	"errors"
	"strings"
)

// Notifier points the application at the notifier service for outbound email
// and Web Push. An empty URL means "not configured": the application keeps its
// own SMTP and VAPID senders and nothing here is validated.
type Notifier struct {
	// URL is the notifier service's base URL.
	URL string `mapstructure:"url"`
	// GRPCURL is the notifier's native gRPC listener. When set, the RPCs go
	// there; empty sends them to URL.
	GRPCURL string `mapstructure:"grpc_url"`
	// Protocol is the RPC wire protocol: grpc (the default) or connect.
	Protocol string `mapstructure:"protocol"`
	// TokenURL is the identity service's OAuth2 token endpoint.
	TokenURL string `mapstructure:"token_url"`
	// ClientID is the backend's service account in the identity service.
	ClientID string `mapstructure:"client_id"`
	// ClientSecret is the service account's secret. Environment only.
	ClientSecret string `mapstructure:"client_secret"`
	// Application is the application code the notifier sends as; it must be
	// the audience of the service account's tokens.
	Application string `mapstructure:"application"`
}

// Enabled reports whether the notifier is configured.
func (c Notifier) Enabled() bool {
	return strings.TrimSpace(c.URL) != ""
}

// WithIdentity fills the settings the identity service account already
// carries: the notifier is reached as the same service account, so its client
// id, secret and token endpoint default to the identity ones. A value set
// explicitly is kept, and a notifier without a URL stays disabled.
func (c Notifier) WithIdentity(id Identity) Notifier {
	if !c.Enabled() {
		return c
	}
	if c.ClientID == "" && c.ClientSecret == "" {
		c.ClientID, c.ClientSecret = id.ClientID, id.ClientSecret
	}
	if c.TokenURL == "" {
		c.TokenURL = id.TokenURL
		if c.TokenURL == "" {
			c.TokenURL = strings.TrimRight(strings.TrimSpace(id.URL), "/") + "/oauth/token"
		}
	}
	if c.Application == "" {
		c.Application = id.Audience
	}

	return c
}

// Validate checks the notifier settings. It is a no-op when no URL is set.
func (c Notifier) Validate() error {
	if !c.Enabled() {
		return nil
	}

	var errs []error
	if c.GRPCURL != "" {
		if err := validateHTTPURL("notifier.grpc_url", c.GRPCURL); err != nil {
			errs = append(errs, err)
		}
	}
	if err := validateProtocol("notifier.protocol", c.Protocol); err != nil {
		errs = append(errs, err)
	}
	if strings.TrimSpace(c.TokenURL) == "" {
		errs = append(errs, errors.New("notifier.token_url is required when notifier.url is set"))
	}
	if c.ClientID == "" || c.ClientSecret == "" {
		errs = append(errs,
			errors.New("notifier.client_id and notifier.client_secret are required when notifier.url is set"))
	}

	return errors.Join(errs...)
}
