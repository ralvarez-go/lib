package koanf

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/go-viper/mapstructure/v2"
	"github.com/knadh/koanf/parsers/toml/v2"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/posflag"
	"github.com/knadh/koanf/v2"
	"github.com/spf13/pflag"

	"go.ralva.dev/lib/config"
)

// EnvConfigFilePrefix prefixes the environment variable that overrides the
// configuration file path: the prefix plus the service name (for example
// CONFIG_FILE_controlplane).
const EnvConfigFilePrefix = "CONFIG_FILE_"

// ConfigType is the only supported file format. TOML is meant to be committed:
// secrets come from the environment, never from the file.
const ConfigType = "toml"

// Options describes one service's configuration sources.
//
// The precedence is flag > environment > TOML > default, without exception.
// Every key the struct decodes must appear in Defaults or in the config file:
// an extra key in the file is a decode error, so a typo fails startup instead
// of being ignored. Environment variables that are bound but unknown to the
// struct cannot be detected, because the process does not own the environment.
type Options[T any] struct {
	// Defaults holds the fallback for every key.
	Defaults map[string]any
	// Env maps each config key to the environment variable that overrides it.
	Env map[string]string
	// Flags, when set, is bound by flag name: a set flag overrides everything.
	Flags *pflag.FlagSet
	// Validate, when set, runs once after decoding.
	Validate func(*T) error
	// Service is the config file name and the suffix of CONFIG_FILE_<Service>.
	Service string
	// Dirs, when set, replaces the default search path.
	Dirs []string
}

// Load builds a T from the service's defaults, environment, optional TOML file
// and flags, in that order of increasing precedence, then validates it.
//
// The file is optional. Its path is CONFIG_FILE_<Service> when set, otherwise
// <Service>.toml is searched in Dirs (or in ., config/, /etc/ and
// /etc/<Service>/ when Dirs is empty).
func Load[T any](o Options[T]) (*T, error) {
	if o.Service == "" {
		return nil, errors.New("koanfconfig: service name is required")
	}
	k := koanf.New(delim)
	if err := loadDefaults(k, o.Defaults); err != nil {
		return nil, err
	}
	if err := loadFile(k, o.Service, o.Dirs); err != nil {
		return nil, err
	}
	if err := loadEnv(k, o.Env); err != nil {
		return nil, err
	}
	if err := loadFlags(k, o.Flags); err != nil {
		return nil, err
	}
	var cfg T
	if err := k.UnmarshalWithConf("", &cfg, unmarshalConf()); err != nil {
		return nil, fmt.Errorf("koanfconfig: decode %s config: %w", o.Service, err)
	}
	if o.Validate != nil {
		if err := o.Validate(&cfg); err != nil {
			return nil, fmt.Errorf("koanfconfig: validate %s config: %w", o.Service, err)
		}
	}
	return &cfg, nil
}

// loadDefaults merges the service's fallback values. Flat "a.b" keys are
// unflattened into the nested maps koanf stores.
func loadDefaults(k *koanf.Koanf, defaults map[string]any) error {
	if len(defaults) == 0 {
		return nil
	}
	if err := k.Load(confmap.Provider(defaults, delim), nil); err != nil {
		return fmt.Errorf("koanfconfig: defaults: %w", err)
	}
	return nil
}

// loadFile merges the TOML file: the CONFIG_FILE_<Service> path when set, else
// the first <Service>.toml found in the search dirs. The file is optional in
// the search case; an explicit path that cannot be read is an error, so a
// typo in CONFIG_FILE_<Service> fails startup instead of falling back.
func loadFile(k *koanf.Koanf, service string, dirs []string) error {
	path := os.Getenv(EnvConfigFilePrefix + service)
	if path == "" {
		found := searchConfig(dirs, service)
		if found == "" {
			return nil
		}
		path = found
	}
	if err := k.Load(file.Provider(path), toml.Parser()); err != nil {
		return fmt.Errorf("koanfconfig: read %s config: %w", service, err)
	}
	return nil
}

// searchConfig returns the first <service>.toml in dirs, or "" when there is
// none.
func searchConfig(dirs []string, service string) string {
	name := service + "." + ConfigType
	for _, dir := range searchDirs(dirs, service) {
		candidate := filepath.Join(dir, name)
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
			return candidate
		}
	}
	return ""
}

// searchDirs returns dirs, or the house default when the caller sets none.
func searchDirs(dirs []string, service string) []string {
	if len(dirs) > 0 {
		return dirs
	}
	return []string{".", "config/", "/etc/", "/etc/" + service + "/"}
}

// loadEnv merges one value per bound key: the environment variable's, after
// <envVar>_FILE has been resolved into <envVar>. An unset or empty variable
// merges nothing, so the file and the defaults stay in place, exactly as the
// viper loader's bindings do.
func loadEnv(k *koanf.Koanf, env map[string]string) error {
	if len(env) == 0 {
		return nil
	}
	values := make(map[string]any, len(env))
	for key, envVar := range env {
		if _, err := config.ResolveFileSecret(envVar); err != nil {
			return fmt.Errorf("koanfconfig: resolve %s: %w", envVar, err)
		}
		if value, ok := os.LookupEnv(envVar); ok && value != "" {
			values[key] = value
		}
	}
	if len(values) == 0 {
		return nil
	}
	if err := k.Load(confmap.Provider(values, delim), nil); err != nil {
		return fmt.Errorf("koanfconfig: environment: %w", err)
	}
	return nil
}

// loadFlags merges the flags the caller set. Only set flags (pflag's Changed)
// take part: an untouched flag keeps its default out of the config, exactly as
// viper's BindPFlags does, so a flag default cannot shadow the file or the
// environment. The nil koanf instance is what makes posflag skip them.
func loadFlags(k *koanf.Koanf, flags *pflag.FlagSet) error {
	if flags == nil {
		return nil
	}
	if err := k.Load(posflag.Provider(flags, delim, nil), nil); err != nil {
		return fmt.Errorf("koanfconfig: bind flags: %w", err)
	}
	return nil
}

// unmarshalConf decodes into mapstructure-tagged structs the way the viper
// loader does: weakly typed (a "5m" environment value becomes a duration),
// unknown keys rejected, so a typo fails startup instead of being ignored.
func unmarshalConf() koanf.UnmarshalConf {
	return koanf.UnmarshalConf{
		Tag: "mapstructure",
		DecoderConfig: &mapstructure.DecoderConfig{
			WeaklyTypedInput: true,
			ErrorUnused:      true,
			DecodeHook: mapstructure.ComposeDecodeHookFunc(
				mapstructure.StringToTimeDurationHookFunc(),
				mapstructure.StringToSliceHookFunc(","),
			),
		},
	}
}
