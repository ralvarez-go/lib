package sections

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// The values of NATS.Events and NATS.AuditSink.
const (
	// BusOff is the default for Events: the application does not read the broker.
	BusOff = "off"
	// BusNATS turns the broker on for that purpose.
	BusNATS = "nats"
	// AuditSinkLocal is the default for AuditSink: audit events stay in the
	// application's own table.
	AuditSinkLocal = "local"
)

// applicationCode is what an application code must match to be a subject token.
var applicationCode = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// NATS points the application at the platform's message broker. Everything is
// opt-in and off by default, so an application without it behaves as before.
type NATS struct {
	// URL is the broker URL, for example nats://nats:4222.
	URL string `mapstructure:"url"`
	// User is this application's NATS user.
	User string `mapstructure:"user"`
	// PasswordFile is the file holding the user's password. The password is
	// never an environment value.
	PasswordFile string `mapstructure:"password_file"`
	// Events says whether the application reads the notifier's delivery
	// events: off (default) or nats.
	Events string `mapstructure:"events"`
	// AuditSink says where audit events go besides the application's own
	// table: local (default) or nats.
	AuditSink string `mapstructure:"audit_sink"`
}

// Enabled reports whether any use of the broker is switched on.
func (c NATS) Enabled() bool {
	return c.Events == BusNATS || c.AuditEnabled()
}

// AuditEnabled reports whether audit events are also published to the broker.
func (c NATS) AuditEnabled() bool {
	return c.AuditSink == BusNATS
}

// ValidateAudit checks that the application code can be a subject token when
// audit events are published: it is the third token of the subject the broker
// lets the application publish on.
func (c NATS) ValidateAudit(application string) error {
	if c.AuditEnabled() && !applicationCode.MatchString(application) {
		return fmt.Errorf("application %q must match %s to be the audit subject's application",
			application, applicationCode)
	}

	return nil
}

// Validate checks the broker settings. It is a no-op while nothing is switched
// on. The notifier must be configured for the events to mean anything.
func (c NATS) Validate(notifierEnabled bool) error {
	switch c.Events {
	case "", BusOff, BusNATS:
	default:
		return fmt.Errorf("nats.events %q must be %s or %s", c.Events, BusOff, BusNATS)
	}
	switch c.AuditSink {
	case "", AuditSinkLocal, BusNATS:
	default:
		return fmt.Errorf("nats.audit_sink %q must be %s or %s", c.AuditSink, AuditSinkLocal, BusNATS)
	}
	if !c.Enabled() {
		return nil
	}

	var errs []error
	if strings.TrimSpace(c.URL) == "" || c.User == "" || c.PasswordFile == "" {
		errs = append(
			errs,
			errors.New(
				"nats.url, nats.user and nats.password_file are required when nats.events or nats.audit_sink is nats",
			),
		)
	}
	if c.Events == BusNATS && !notifierEnabled {
		errs = append(
			errs,
			errors.New("nats.events=nats needs the notifier (notifier.url): its events are what is read"),
		)
	}

	return errors.Join(errs...)
}
