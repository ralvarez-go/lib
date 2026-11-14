package viper_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	viperlib "go.ralva.dev/lib/config/viper"
)

type testConfig struct {
	Addr  string `mapstructure:"addr"`
	Level int    `mapstructure:"level"`
}

// writeConfig writes body as <service>.toml in dir and returns the path.
func writeConfig(t *testing.T, dir, service, body string) string {
	t.Helper()

	path := filepath.Join(dir, service+".toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return path
}

func TestLoadDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := viperlib.Load[testConfig](viperlib.Options[testConfig]{
		Service:  "svc",
		Defaults: map[string]any{"addr": ":9000", "level": 1},
		Dirs:     []string{t.TempDir()},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Addr != ":9000" || cfg.Level != 1 {
		t.Fatalf("got %+v, want defaults", cfg)
	}
}

func TestLoadFileOverridesDefault(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeConfig(t, dir, "svc", "addr = \":9001\"\n")

	cfg, err := viperlib.Load[testConfig](viperlib.Options[testConfig]{
		Service:  "svc",
		Defaults: map[string]any{"addr": ":9000", "level": 1},
		Dirs:     []string{dir},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Addr != ":9001" {
		t.Fatalf("got addr %q, want the file value", cfg.Addr)
	}
	if cfg.Level != 1 {
		t.Fatalf("got level %d, want the default", cfg.Level)
	}
}

func TestLoadEnvOverridesFile(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "svc", "addr = \":9001\"\n")
	t.Setenv("LIB_CONFIG_TEST_ADDR", ":9002")

	cfg, err := viperlib.Load[testConfig](viperlib.Options[testConfig]{
		Service:  "svc",
		Defaults: map[string]any{"addr": ":9000", "level": 1},
		Env:      map[string]string{"addr": "LIB_CONFIG_TEST_ADDR"},
		Dirs:     []string{dir},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Addr != ":9002" {
		t.Fatalf("got addr %q, want the environment value", cfg.Addr)
	}
}

func TestLoadFlagOverridesEnv(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "svc", "addr = \":9001\"\n")
	t.Setenv("LIB_CONFIG_TEST_ADDR", ":9002")

	flags := pflag.NewFlagSet("svc", pflag.ContinueOnError)
	flags.String("addr", "", "")
	if err := flags.Set("addr", ":9003"); err != nil {
		t.Fatalf("set flag: %v", err)
	}

	cfg, err := viperlib.Load[testConfig](viperlib.Options[testConfig]{
		Service:  "svc",
		Defaults: map[string]any{"addr": ":9000", "level": 1},
		Env:      map[string]string{"addr": "LIB_CONFIG_TEST_ADDR"},
		Flags:    flags,
		Dirs:     []string{dir},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Addr != ":9003" {
		t.Fatalf("got addr %q, want the flag value", cfg.Addr)
	}
}

func TestLoadConfigFileOverride(t *testing.T) {
	dir := t.TempDir()
	path := writeConfig(t, dir, "elsewhere", "addr = \":9004\"\n")
	t.Setenv(viperlib.EnvConfigFilePrefix+"svc", path)

	cfg, err := viperlib.Load[testConfig](viperlib.Options[testConfig]{
		Service:  "svc",
		Defaults: map[string]any{"addr": ":9000", "level": 1},
		Dirs:     []string{t.TempDir()},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Addr != ":9004" {
		t.Fatalf("got addr %q, want the CONFIG_FILE value", cfg.Addr)
	}
}

func TestLoadRejectsUnknownFileKey(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeConfig(t, dir, "svc", "adr = \":9001\"\n")

	_, err := viperlib.Load[testConfig](viperlib.Options[testConfig]{
		Service:  "svc",
		Defaults: map[string]any{"addr": ":9000", "level": 1},
		Dirs:     []string{dir},
	})
	if err == nil {
		t.Fatal("expected an error for the unknown key")
	}
	if !strings.Contains(err.Error(), "adr") {
		t.Fatalf("error does not name the offending key: %v", err)
	}
}

func TestLoadValidation(t *testing.T) {
	t.Parallel()

	_, err := viperlib.Load[testConfig](viperlib.Options[testConfig]{
		Service:  "svc",
		Defaults: map[string]any{"addr": "", "level": 1},
		Dirs:     []string{t.TempDir()},
		Validate: func(cfg *testConfig) error {
			if cfg.Addr == "" {
				return os.ErrInvalid
			}

			return nil
		},
	})
	if err == nil {
		t.Fatal("expected a validation error")
	}
}

func TestLoadRequiresService(t *testing.T) {
	t.Parallel()

	_, err := viperlib.Load[testConfig](viperlib.Options[testConfig]{})
	if err == nil {
		t.Fatal("expected an error for an empty service name")
	}
}
