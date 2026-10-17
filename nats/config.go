package natskit

import (
	"fmt"
	"log/slog"
	"strings"
	"time"
)

const (
	defaultConnectTimeout = 5 * time.Second
	defaultPublishTimeout = 5 * time.Second
	reconnectWait         = 2 * time.Second
)

// Config describes one connection to the broker. URL and PasswordFile are
// required; everything else has a default.
type Config struct {
	// Logger receives operational logs, never a message body. Nil means
	// slog.Default().
	Logger *slog.Logger
	// Metrics holds the Prometheus instruments. Share one value between the
	// clients of a process (a second NewMetrics on the same registerer would
	// collide); nil keeps a private, unregistered set.
	Metrics *Metrics
	// URL is the server URL, for example nats://nats:4222.
	URL string
	// User is the NATS user name.
	User string
	// PasswordFile is the file holding the user's password. The password is a
	// secret and is never read from an environment value.
	PasswordFile string
	// Name identifies the client to the server, for example "notifier-service".
	Name string
	// InboxPrefix is the subject prefix of this client's reply inbox. Empty means
	// "_INBOX.<User>" (or the library default when User is empty), so a
	// user's permissions can be limited to its own replies with "_INBOX.<User>.>"
	// and no user can read another's. It must be a plain dotted subject with no
	// wildcard, space or trailing dot.
	InboxPrefix string
	// ConnectTimeout bounds the initial connection; zero means five seconds.
	ConnectTimeout time.Duration
	// PublishTimeout bounds one publish and its acknowledgement; zero means five
	// seconds.
	PublishTimeout time.Duration
}

// inboxPrefix is the reply-inbox prefix for the config: the explicit one, else one per user, else ""
// for the library default.
// It reports an error for a value that cannot be part of a subject, so a user name with a dot or a
// wildcard can never widen the permission it is meant to narrow.
func (c Config) inboxPrefix() (string, error) {
	prefix := c.InboxPrefix
	if prefix == "" {
		if c.User == "" {
			return "", nil
		}
		prefix = "_INBOX." + c.User
	}
	if !validSubject(prefix) {
		return "", fmt.Errorf("natskit: %q is not a valid inbox prefix", prefix)
	}

	return prefix, nil
}

// validSubject reports whether s is a plain dotted subject: non-empty tokens of letters, digits,
// "_" and "-", no wildcard, space or empty token.
func validSubject(s string) bool {
	if s == "" {
		return false
	}
	for token := range strings.SplitSeq(s, ".") {
		if token == "" {
			return false
		}
		for _, r := range token {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			default:
				return false
			}
		}
	}

	return true
}

// withDefaults fills every unset field.
func (c Config) withDefaults() Config {
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
	if c.ConnectTimeout <= 0 {
		c.ConnectTimeout = defaultConnectTimeout
	}
	if c.PublishTimeout <= 0 {
		c.PublishTimeout = defaultPublishTimeout
	}

	return c
}
