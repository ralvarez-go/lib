// Package config holds the house configuration helpers: file-sourced secrets,
// environment decoding and the viper binding.
//
// It resolves file-sourced secrets: for an environment variable
// VAR, an accompanying VAR_FILE may point at a file whose contents become VAR.
// This lets a deployment mount secrets as files -- Docker Compose `secrets:`,
// systemd `LoadCredential=` -- instead of putting the value in the environment,
// the same shape cloudflared's TUNNEL_TOKEN_FILE uses.
//
// The root package is stdlib-only; the viper-specific helpers live in the
// viper subpackage, so a consumer that only needs file resolution never
// compiles viper.
//
// # Which API to use
//
// A binary that assembles one configuration struct uses viper.Load: it takes
// the whole struct and applies flag > environment > TOML > default precedence,
// rejects keys the struct does not consume, and validates once.
//
// The package-level readers (String, Int, Bool, Duration, List and Secret) read
// one value from the ambient environment at the point of use. They are the
// low-precedence fallback for a value that no flag or file overrides -- a
// library's default, a test, a small command -- not the way to build a
// service's configuration. A new call site in a service should reach for Load.
//
// File-sourced secrets apply to both: ResolveFileSecret and ResolveFileSecrets
// copy VAR_FILE into VAR before Load runs, and ReadFileSecret reads one without
// touching the environment when the value stays in a struct.
package config

import (
	"fmt"
	"os"
	"strings"
)

// fileSuffix is appended to an environment variable's name to get the name of
// the variable that points at the file holding its value.
const fileSuffix = "_FILE"

// FileSecretName returns the name of the environment variable that points at
// the file holding variable's value: variable + "_FILE".
func FileSecretName(variable string) string {
	return variable + fileSuffix
}

// ReadFileSecret reads the file named by <variable>_FILE, if that variable is
// set, and returns its contents with the trailing newline trimmed. ok reports
// whether a file was used. Unlike ResolveFileSecret it leaves the environment
// untouched, so a caller can keep the value in a config struct.
//
// An unset or blank <variable>_FILE is a no-op (ok=false, err=nil); a set but
// unreadable file is an error, so a misconfigured secret fails closed rather
// than running without it.
func ReadFileSecret(variable string) (value string, ok bool, err error) {
	name := FileSecretName(variable)
	path := strings.TrimSpace(os.Getenv(name))
	if path == "" {
		return "", false, nil
	}

	body, err := os.ReadFile(path)
	if err != nil {
		return "", false, fmt.Errorf("config: read %s: %w", name, err)
	}

	return strings.TrimRight(string(body), "\r\n"), true, nil
}

// ResolveFileSecret reads the file named by <variable>_FILE, if that variable
// is set, into variable. It reports whether a file was used.
//
// An unset or blank <variable>_FILE is a no-op (ok=false, err=nil); a set but
// unreadable file is an error, so a misconfigured secret fails closed rather
// than running without it. A trailing newline is trimmed, which is what a
// secret file written by an editor or echo carries.
func ResolveFileSecret(variable string) (ok bool, err error) {
	value, ok, err := ReadFileSecret(variable)
	if err != nil || !ok {
		return false, err
	}

	if err := os.Setenv(variable, value); err != nil {
		return false, fmt.Errorf("config: set %s from %s: %w", variable, FileSecretName(variable), err)
	}

	return true, nil
}

// ResolveFileSecrets resolves every variable in vars, in order, per
// ResolveFileSecret. The first error stops the loop and is returned.
func ResolveFileSecrets(vars ...string) error {
	for _, variable := range vars {
		if _, err := ResolveFileSecret(variable); err != nil {
			return err
		}
	}

	return nil
}
