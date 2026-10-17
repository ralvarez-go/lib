package natskit

import (
	"log/slog"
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
	// ConnectTimeout bounds the initial connection; zero means five seconds.
	ConnectTimeout time.Duration
	// PublishTimeout bounds one publish and its acknowledgement; zero means five
	// seconds.
	PublishTimeout time.Duration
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
