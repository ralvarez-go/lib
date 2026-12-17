package sections

import "errors"

// WebPush holds the Web Push (VAPID) settings. Empty keys mean "push not
// configured": the push routes answer 503 and nothing is sent.
type WebPush struct {
	// PublicKey and PrivateKey are the VAPID keypair (base64url).
	PublicKey string `mapstructure:"public_key"`
	// PrivateKey is the VAPID private key. Environment only.
	PrivateKey string `mapstructure:"private_key"`
	// Subject is the VAPID contact, a mailto: or https: URL.
	Subject string `mapstructure:"subject"`
}

// Enabled reports whether a VAPID keypair is configured.
func (c WebPush) Enabled() bool {
	return c.PublicKey != "" && c.PrivateKey != ""
}

// Validate checks the push settings. It is a no-op when no key is set; a
// half-configured keypair or a missing subject is rejected.
func (c WebPush) Validate() error {
	if c.PublicKey == "" && c.PrivateKey == "" {
		return nil
	}

	var errs []error
	if !c.Enabled() {
		errs = append(errs, errors.New("push.public_key and push.private_key must be set together"))
	}
	if c.Subject == "" {
		errs = append(errs, errors.New("push.subject is required when push keys are set"))
	}

	return errors.Join(errs...)
}

// ValidateWith is Validate for a deployment that may deliver through the
// notifier: there the private key and subject live in the notifier, so a public
// key alone is a complete configuration (it is what the browser subscribes
// with). A private key without its public key is still an error.
func (c WebPush) ValidateWith(notifierEnabled bool) error {
	if !notifierEnabled {
		return c.Validate()
	}
	if c.PrivateKey != "" && c.PublicKey == "" {
		return errors.New("push.private_key requires push.public_key")
	}

	return nil
}
