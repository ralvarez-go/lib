// Package viperconfig adapts viper to the secrets-store convention: secrets
// come from the environment (possibly through a <VAR>_FILE indirection, see the
// parent viperkit package), never from a committed config file.
//
// It is a subpackage so viper's dependency tree is only pulled in by consumers
// that want file/env-driven configuration; the parent package stays stdlib-only.
package viperconfig

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"

	"github.com/ralvarezdev/viperkit"
)

// RejectFileSecrets returns an error when v's loaded config file is TOML and
// defines any of keys. A TOML file is meant to be committed or shared, so a
// secret in it is a mistake; environment variables still set those keys freely.
//
// Non-TOML files (legacy YAML) are not checked, so existing deployments keep
// working until they migrate.
func RejectFileSecrets(v *viper.Viper, keys ...string) error {
	if !strings.EqualFold(filepath.Ext(v.ConfigFileUsed()), ".toml") {
		return nil
	}

	var found []string
	for _, key := range keys {
		if v.InConfig(key) {
			found = append(found, key)
		}
	}

	if len(found) == 0 {
		return nil
	}

	return fmt.Errorf(
		"config file %s defines secrets (%s): set them through the environment instead",
		v.ConfigFileUsed(), strings.Join(found, ", "),
	)
}

// BindEnv resolves <envVar>_FILE into envVar (viperkit.ResolveFileSecret) and
// then binds key to envVar, so a file-sourced secret and an inline value are
// indistinguishable to the rest of the config.
func BindEnv(v *viper.Viper, key, envVar string) error {
	if _, err := viperkit.ResolveFileSecret(envVar); err != nil {
		return fmt.Errorf("viperconfig: resolve %s: %w", envVar, err)
	}

	if err := v.BindEnv(key, envVar); err != nil {
		return fmt.Errorf("viperconfig: bind %s to %s: %w", key, envVar, err)
	}

	return nil
}
