package sections

import "strings"

// Valkey points the application at a Valkey (Redis-compatible) instance.
type Valkey struct {
	// DSN is the connection string; it carries a password, so it is
	// environment-only (or read from a file through the *_FILE convention).
	DSN string `mapstructure:"dsn"`
}

// Enabled reports whether a DSN is configured.
func (c Valkey) Enabled() bool {
	return strings.TrimSpace(c.DSN) != ""
}
