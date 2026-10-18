// Package envconfig reads a service's runtime configuration from the process
// environment: strings, numbers, durations, booleans and lists with defaults,
// and secrets that may come from a mounted file.
//
// The getters are lenient by design for plain settings: an unset, blank or
// unparsable value yields the fallback, so a typo degrades to the documented
// default. Secrets are the opposite. A secret named by <KEY>_FILE that cannot be
// read is an error, never a silent fallback to the inline value or to empty,
// because running without the secret you asked for hides a broken deployment.
//
// The package is stdlib-only (it reuses the root viperkit file resolution), so a
// service that does not use viper can take it without compiling viper.
package envconfig

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ralvarezdev/viperkit"
)

// Secrets collects the errors of many Secret reads, so a Load function that
// returns a config struct can read every secret in a literal and check once at
// the end. The zero value is ready to use.
type Secrets struct {
	errs []error
}

// String returns the trimmed value of key, or fallback when it is unset or
// blank.
func String(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}

	return fallback
}

// Int returns key as a positive integer, or fallback when it is unset, blank,
// unparsable, zero or negative.
func Int(key string, fallback int) int {
	if parsed, ok := parseInt(key); ok && parsed > 0 {
		return parsed
	}

	return fallback
}

// NonNegativeInt returns key as a whole number where zero is a real answer (it
// switches a feature off), or fallback when it is unset, blank, unparsable or
// negative.
func NonNegativeInt(key string, fallback int) int {
	if parsed, ok := parseInt(key); ok && parsed >= 0 {
		return parsed
	}

	return fallback
}

// Duration returns key as a positive Go duration ("90s", "15m"), or fallback
// when it is unset, blank, unparsable, zero or negative.
func Duration(key string, fallback time.Duration) time.Duration {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			return parsed
		}
	}

	return fallback
}

// Bool reports whether key is set to a truthy value: "1", "true", "yes" or "on",
// in any case. Anything else, including unset, is false.
func Bool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// List splits key on commas, trimming spaces and dropping empty entries. An
// unset or blank key is nil.
func List(key string) []string {
	var out []string
	for part := range strings.SplitSeq(os.Getenv(key), ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}

	return out
}

// Secret returns the secret named key: the contents of the file named by
// <key>_FILE when that is set, otherwise the value of key. Surrounding space is
// trimmed. A <key>_FILE that is set but cannot be read is an error and the
// inline value is not used; an unset secret is "" with no error.
func Secret(key string) (string, error) {
	value, ok, err := viperkit.ReadFileSecret(key)
	if err != nil {
		return "", fmt.Errorf("envconfig: %w", err)
	}
	if ok {
		return strings.TrimSpace(value), nil
	}

	return strings.TrimSpace(os.Getenv(key)), nil
}

// Get returns the secret named key, as Secret does, and records a read error
// for Err. After an error it returns "".
func (s *Secrets) Get(key string) string {
	value, err := Secret(key)
	if err != nil {
		s.errs = append(s.errs, err)

		return ""
	}

	return value
}

// Err returns the recorded read errors joined, or nil when every secret read
// succeeded.
func (s *Secrets) Err() error {
	return errors.Join(s.errs...) //nolint:wrapcheck // the joined errors are already wrapped
}

// parseInt parses key as a base-10 integer.
func parseInt(key string) (int, bool) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return 0, false
	}
	parsed, err := strconv.Atoi(value)

	return parsed, err == nil
}
