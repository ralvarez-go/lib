package viper

import (
	"errors"
	"fmt"
	"os"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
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
		return nil, errors.New("viperconfig: service name is required")
	}

	v := viper.New()
	v.SetConfigType(ConfigType)

	for key, value := range o.Defaults {
		v.SetDefault(key, value)
	}

	for key, envVar := range o.Env {
		if err := BindEnv(v, key, envVar); err != nil {
			return nil, err
		}
	}

	if o.Flags != nil {
		if err := v.BindPFlags(o.Flags); err != nil {
			return nil, fmt.Errorf("viperconfig: bind flags: %w", err)
		}
	}

	if file := os.Getenv(EnvConfigFilePrefix + o.Service); file != "" {
		v.SetConfigFile(file)
	} else {
		v.SetConfigName(o.Service)
		for _, dir := range searchDirs(o.Dirs, o.Service) {
			v.AddConfigPath(dir)
		}
	}

	var notFound viper.ConfigFileNotFoundError
	if err := v.ReadInConfig(); err != nil && !errors.As(err, &notFound) {
		return nil, fmt.Errorf("viperconfig: read %s config: %w", o.Service, err)
	}

	var cfg T
	if err := v.Unmarshal(&cfg, withUnusedKeysRejected); err != nil {
		return nil, fmt.Errorf("viperconfig: decode %s config: %w", o.Service, err)
	}

	if o.Validate != nil {
		if err := o.Validate(&cfg); err != nil {
			return nil, fmt.Errorf("viperconfig: validate %s config: %w", o.Service, err)
		}
	}

	return &cfg, nil
}

// withUnusedKeysRejected turns a file or default key the struct does not
// consume into a decode error.
func withUnusedKeysRejected(cfg *mapstructure.DecoderConfig) {
	cfg.ErrorUnused = true
}

// searchDirs returns dirs, or the house default when the caller sets none.
func searchDirs(dirs []string, service string) []string {
	if len(dirs) > 0 {
		return dirs
	}

	return []string{".", "config/", "/etc/", "/etc/" + service + "/"}
}
