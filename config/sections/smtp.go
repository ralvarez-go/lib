package sections

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"strings"
	"time"
)

// Accepted values for SMTP.TLS.
const (
	// SMTPTLSAuto lets the client choose from what the server offers.
	SMTPTLSAuto = "auto"
	// SMTPTLSStartTLS upgrades a plain connection with STARTTLS.
	SMTPTLSStartTLS = "starttls"
	// SMTPTLSImplicit is TLS from the first byte.
	SMTPTLSImplicit = "implicit"
	// SMTPTLSNone is a plain connection, accepted only for local hosts.
	SMTPTLSNone = "none"
)

// smtpPortMax is the highest valid TCP port.
const smtpPortMax = 65535

// smtpLocalHostSuffixes are the host-name suffixes treated as local for an
// unencrypted connection.
var smtpLocalHostSuffixes = []string{".local", ".internal"}

// smtpLocalHosts are the exact host names treated as local for tls=none.
var smtpLocalHosts = map[string]struct{}{
	"localhost": {},
	"127.0.0.1": {},
	"::1":       {},
	"mailpit":   {},
}

// SMTP holds outbound mail settings. An empty Host means "no SMTP configured":
// the application keeps its log-only mailer and no other field is validated.
type SMTP struct {
	// Host is the SMTP server; empty disables the section.
	Host string `mapstructure:"host"`
	// Username and Password authenticate the sender.
	Username string `mapstructure:"username"`
	// Password is the sender's secret. Environment only.
	Password string `mapstructure:"password"`
	// From is the envelope sender address.
	From string `mapstructure:"from"`
	// FromName is the display name beside From.
	FromName string `mapstructure:"from_name"`
	// TLS is the transport security mode: auto, starttls (default), implicit
	// or none. None is only accepted for local hosts.
	TLS string `mapstructure:"tls"`
	// LocalName is the optional name announced in EHLO/HELO.
	LocalName string `mapstructure:"local_name"`
	// Timeout bounds one delivery attempt.
	Timeout time.Duration `mapstructure:"timeout"`
	// Port is the SMTP port.
	Port int `mapstructure:"port"`
}

// Enabled reports whether real SMTP delivery is configured.
func (c SMTP) Enabled() bool {
	return strings.TrimSpace(c.Host) != ""
}

// EffectiveTLS returns the TLS mode with the default (starttls) applied to an
// empty value.
func (c SMTP) EffectiveTLS() string {
	mode := strings.ToLower(strings.TrimSpace(c.TLS))
	if mode == "" {
		return SMTPTLSStartTLS
	}

	return mode
}

// IsLocalSMTPHost reports whether host is a loopback/private development host
// where an unencrypted connection is acceptable.
func IsLocalSMTPHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.TrimSuffix(h, ".")
	if _, ok := smtpLocalHosts[h]; ok {
		return true
	}
	for _, suffix := range smtpLocalHostSuffixes {
		if strings.HasSuffix(h, suffix) {
			return true
		}
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}

	return false
}

// Validate checks the SMTP settings. It is a no-op when no host is set
// (log-only mailer). Every problem is reported, joined.
func (c SMTP) Validate() error {
	if !c.Enabled() {
		return nil
	}

	var errs []error
	if c.Port < 1 || c.Port > smtpPortMax {
		errs = append(errs, fmt.Errorf("smtp.port %d out of range 1-%d", c.Port, smtpPortMax))
	}
	if _, err := mail.ParseAddress(c.From); err != nil {
		errs = append(errs, fmt.Errorf("smtp.from: %w", err))
	}
	if c.Timeout < 0 {
		errs = append(errs, errors.New("smtp.timeout must not be negative"))
	}

	mode := c.EffectiveTLS()
	switch mode {
	case SMTPTLSAuto, SMTPTLSStartTLS, SMTPTLSImplicit:
	case SMTPTLSNone:
		if !IsLocalSMTPHost(c.Host) {
			errs = append(errs, fmt.Errorf(
				"smtp.tls=none is refused for host %q: unencrypted SMTP is only allowed "+
					"for localhost, loopback addresses, mailpit and *.local/*.internal hosts",
				c.Host))
		}
	default:
		errs = append(errs, fmt.Errorf(
			"smtp.tls %q invalid: use auto, starttls, implicit or none", c.TLS))
	}

	if mode != SMTPTLSNone && (c.Username == "" || c.Password == "") {
		errs = append(errs, errors.New("smtp.username and smtp.password are required unless smtp.tls=none"))
	}

	return errors.Join(errs...)
}
