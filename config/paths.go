package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// XDGConfigHomeEnv names the environment variable that overrides the base of
// the per-user config directory.
const XDGConfigHomeEnv = "XDG_CONFIG_HOME"

var (
	// ErrUnsetVariable is wrapped when a path names a variable that is not set.
	ErrUnsetVariable = errors.New("unset variable")
	// ErrNoHome is wrapped when a path needs the home directory and it cannot be
	// resolved.
	ErrNoHome = errors.New("home directory is unknown")
)

// AppConfigDir returns name's directory under the user config base:
// $XDG_CONFIG_HOME/<name> when the variable is set, else ~/.config/<name>.
//
// It is the base for a service's own files (a TOML config, a cache, a state
// file), not a file search path: a service that also reads a checked-in or
// system-wide file adds those places itself.
func AppConfigDir(name string) (string, error) {
	if name == "" {
		return "", errors.New("config: application name is required")
	}
	if base := os.Getenv(XDGConfigHomeEnv); base != "" {
		return filepath.Join(base, name), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNoHome, err)
	}
	return filepath.Join(home, ".config", name), nil
}

// AppConfigDirs is [AppConfigDir] as the search-path slice viper takes. It is
// nil when the directory cannot be resolved, so use [AppConfigDir] when the
// caller can report the failure.
func AppConfigDirs(name string) []string {
	dir, err := AppConfigDir(name)
	if err != nil {
		return nil
	}
	return []string{dir}
}

// Expand expands $VAR and ${VAR}, and a leading ~ or ~/ into the home directory.
// A variable that is not set is an error that names it, so a missing HOME or
// token does not become an empty path. A ~user form is left as written: the
// process does not resolve other accounts.
func Expand(path string) (string, error) {
	var missing []string
	expanded := os.Expand(path, func(name string) string {
		value, ok := os.LookupEnv(name)
		if !ok {
			missing = append(missing, name)
		}
		return value
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("%w: %s", ErrUnsetVariable, strings.Join(missing, ", "))
	}
	if expanded != "~" && !strings.HasPrefix(expanded, "~/") {
		return expanded, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNoHome, err)
	}
	return filepath.Join(home, strings.TrimPrefix(expanded, "~")), nil
}
