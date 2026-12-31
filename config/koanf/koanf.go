// Package koanf adapts koanf to the secrets-store convention: secrets come
// from the environment (possibly through a <VAR>_FILE indirection, see the
// parent config package), never from a committed config file.
//
// It is a subpackage so koanf's dependency tree is only pulled in by consumers
// that want file/env-driven configuration; the parent package stays stdlib-only.
package koanf

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/v2"

	"go.ralva.dev/lib/config"
)

// delim is the key separator for nested config keys ("auth.jwt_secret").
const delim = "."

// RejectFileSecrets returns an error when path names a TOML file and k, loaded
// from that file, defines any of keys. A TOML file is meant to be committed or
// shared, so a secret in it is a mistake; environment variables still set
// those keys freely.
//
// Non-TOML files (legacy YAML) are not checked, so existing deployments keep
// working until they migrate. Load only the file into k before calling: a key
// a default or an environment variable set also lives in k, and the check
// cannot tell which source put it there.
func RejectFileSecrets(path string, k *koanf.Koanf, keys ...string) error {
	if !strings.EqualFold(filepath.Ext(path), ".toml") {
		return nil
	}
	var found []string
	for _, key := range keys {
		if k.Exists(key) {
			found = append(found, key)
		}
	}
	if len(found) == 0 {
		return nil
	}
	return fmt.Errorf(
		"config file %s defines secrets (%s): set them through the environment instead",
		path, strings.Join(found, ", "),
	)
}

// BindEnv resolves <envVar>_FILE into envVar (config.ResolveFileSecret) and
// merges key's environment value into k, so a file-sourced secret and an
// inline value are indistinguishable to the rest of the config.
//
// koanf snapshots its sources when they load, so call BindEnv after the
// lower-precedence sources (defaults, file) are in k: the merged value
// overrides them. An unset or empty environment variable merges nothing and
// leaves what k already holds in place.
func BindEnv(k *koanf.Koanf, key, envVar string) error {
	if _, err := config.ResolveFileSecret(envVar); err != nil {
		return fmt.Errorf("koanfconfig: resolve %s: %w", envVar, err)
	}
	value, ok := os.LookupEnv(envVar)
	if !ok || value == "" {
		return nil
	}
	if err := k.Load(confmap.Provider(map[string]any{key: value}, delim), nil); err != nil {
		return fmt.Errorf("koanfconfig: bind %s to %s: %w", key, envVar, err)
	}
	return nil
}
