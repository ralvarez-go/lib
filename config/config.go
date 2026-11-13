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
// viperconfig subpackage, so a consumer that only needs file resolution never
// compiles viper.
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
		return "", false, fmt.Errorf("viperkit: read %s: %w", name, err)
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
		return false, fmt.Errorf("viperkit: set %s from %s: %w", variable, FileSecretName(variable), err)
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
