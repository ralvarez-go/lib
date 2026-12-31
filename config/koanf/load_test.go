package koanf_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/pflag"

	koanflib "go.ralva.dev/lib/config/koanf"
)

type testConfig struct {
	Addr  string `mapstructure:"addr"`
	Level int    `mapstructure:"level"`
}

type serverConfig struct {
	Addr string `mapstructure:"addr"`
	Port int    `mapstructure:"port"`
}

type richConfig struct {
	Addr    string        `mapstructure:"addr"`
	Hosts   []string      `mapstructure:"hosts"`
	Server  serverConfig  `mapstructure:"server"`
	Level   int           `mapstructure:"level"`
	Timeout time.Duration `mapstructure:"timeout"`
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

func TestLoadPrecedence(t *testing.T) {
	const addrVar = "KOANFLIB_TEST_ADDR"
	tests := []struct {
		name       string
		file       string            // TOML body for <service>.toml in the search dir; "" writes none
		configFile string            // TOML body for the CONFIG_FILE_<service> target; "" leaves it unset
		secret     string            // written to a file and referenced as <addrVar>_FILE when set
		env        map[string]string // environment variables to set before Load
		bind       map[string]string // config key -> environment variable
		flagDef    string            // default of the "addr" flag; "" leaves the flag undefined
		setFlag    string            // value to set the "addr" flag to; "" leaves it unset
		wantAddr   string
		wantLevel  int
	}{
		{
			name:      "defaults only",
			wantAddr:  ":9000",
			wantLevel: 1,
		},
		{
			name:      "file overrides default",
			file:      "addr = \":9001\"\n",
			wantAddr:  ":9001",
			wantLevel: 1,
		},
		{
			name:      "env overrides file",
			file:      "addr = \":9001\"\n",
			env:       map[string]string{addrVar: ":9002"},
			bind:      map[string]string{"addr": addrVar},
			wantAddr:  ":9002",
			wantLevel: 1,
		},
		{
			name:      "set flag overrides env",
			file:      "addr = \":9001\"\n",
			env:       map[string]string{addrVar: ":9002"},
			bind:      map[string]string{"addr": addrVar},
			flagDef:   ":9999",
			setFlag:   ":9003",
			wantAddr:  ":9003",
			wantLevel: 1,
		},
		{
			name:      "unset flag keeps env",
			file:      "addr = \":9001\"\n",
			env:       map[string]string{addrVar: ":9002"},
			bind:      map[string]string{"addr": addrVar},
			flagDef:   ":9999",
			wantAddr:  ":9002",
			wantLevel: 1,
		},
		{
			name:      "empty env merges nothing",
			file:      "addr = \":9001\"\n",
			env:       map[string]string{addrVar: ""},
			bind:      map[string]string{"addr": addrVar},
			wantAddr:  ":9001",
			wantLevel: 1,
		},
		{
			name:       "config file override",
			configFile: "addr = \":9004\"\n",
			wantAddr:   ":9004",
			wantLevel:  1,
		},
		{
			name:      "file secret via env",
			secret:    "s3cret\n",
			bind:      map[string]string{"addr": addrVar},
			wantAddr:  "s3cret",
			wantLevel: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.file != "" {
				writeConfig(t, dir, "svc", tt.file)
			}
			if tt.configFile != "" {
				path := writeConfig(t, t.TempDir(), "elsewhere", tt.configFile)
				t.Setenv(koanflib.EnvConfigFilePrefix+"svc", path)
			}
			if tt.secret != "" {
				path := filepath.Join(dir, "secret")
				if err := os.WriteFile(path, []byte(tt.secret), 0o600); err != nil {
					t.Fatalf("write secret: %v", err)
				}
				t.Setenv(addrVar, "inline")
				t.Setenv(addrVar+"_FILE", path)
			}
			for name, value := range tt.env {
				t.Setenv(name, value)
			}
			var flags *pflag.FlagSet
			if tt.flagDef != "" {
				flags = pflag.NewFlagSet("svc", pflag.ContinueOnError)
				flags.String("addr", tt.flagDef, "")
				if tt.setFlag != "" {
					if err := flags.Set("addr", tt.setFlag); err != nil {
						t.Fatalf("set flag: %v", err)
					}
				}
			}
			cfg, err := koanflib.Load[testConfig](koanflib.Options[testConfig]{
				Service:  "svc",
				Defaults: map[string]any{"addr": ":9000", "level": 1},
				Env:      tt.bind,
				Flags:    flags,
				Dirs:     []string{dir},
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.Addr != tt.wantAddr || cfg.Level != tt.wantLevel {
				t.Fatalf("got %+v, want addr %q level %d", cfg, tt.wantAddr, tt.wantLevel)
			}
		})
	}
}

func TestLoadDecoding(t *testing.T) {
	t.Parallel()

	tests := []struct {
		defaults map[string]any
		check    func(t *testing.T, cfg *richConfig)
		name     string
		file     string
	}{
		{
			name:     "duration from string",
			defaults: map[string]any{"timeout": "5m"},
			check: func(t *testing.T, cfg *richConfig) {
				t.Helper()
				if cfg.Timeout != 5*time.Minute {
					t.Fatalf("got timeout %v, want 5m", cfg.Timeout)
				}
			},
		},
		{
			name:     "slice from comma string",
			defaults: map[string]any{"hosts": "a,b,c"},
			check: func(t *testing.T, cfg *richConfig) {
				t.Helper()
				if got := strings.Join(cfg.Hosts, ","); got != "a,b,c" {
					t.Fatalf("got hosts %q, want %q", got, "a,b,c")
				}
			},
		},
		{
			name:     "nested dotted defaults",
			defaults: map[string]any{"server.addr": ":9000", "server.port": 8080},
			check: func(t *testing.T, cfg *richConfig) {
				t.Helper()
				if cfg.Server.Addr != ":9000" || cfg.Server.Port != 8080 {
					t.Fatalf("got %+v, want the unflattened server section", cfg.Server)
				}
			},
		},
		{
			name:     "file overrides nested default",
			file:     "[server]\naddr = \":9001\"\nport = 8081\n",
			defaults: map[string]any{"server.addr": ":9000", "server.port": 8080},
			check: func(t *testing.T, cfg *richConfig) {
				t.Helper()
				if cfg.Server.Addr != ":9001" || cfg.Server.Port != 8081 {
					t.Fatalf("got %+v, want the file's server section", cfg.Server)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			if tt.file != "" {
				writeConfig(t, dir, "svc", tt.file)
			}
			cfg, err := koanflib.Load[richConfig](koanflib.Options[richConfig]{
				Service:  "svc",
				Defaults: tt.defaults,
				Dirs:     []string{dir},
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tt.check(t, cfg)
		})
	}
}

func TestLoadErrors(t *testing.T) {
	const addrVar = "KOANFLIB_TEST_ADDR"
	tests := []struct {
		name       string
		service    string
		fileBody   string // TOML body for <service>.toml in the search dir; "" writes none
		configFile string // when set, CONFIG_FILE_<service> points at this missing file
		secretVar  string // when set, the variable and its _FILE point at an unreadable file
		wantSubstr string
	}{
		{
			name:       "empty service",
			wantSubstr: "service name is required",
		},
		{
			name:       "unknown file key",
			service:    "svc",
			fileBody:   "adr = \":9001\"",
			wantSubstr: "adr",
		},
		{
			name:       "missing config file",
			service:    "svc",
			configFile: "nope.toml",
			wantSubstr: "read svc config",
		},
		{
			name:       "unreadable secret file",
			service:    "svc",
			secretVar:  addrVar,
			wantSubstr: "resolve",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := koanflib.Options[testConfig]{
				Service:  tt.service,
				Defaults: map[string]any{"addr": ":9000", "level": 1},
				Env:      map[string]string{"addr": addrVar},
			}
			if tt.fileBody != "" {
				dir := t.TempDir()
				writeConfig(t, dir, "svc", tt.fileBody+"\n")
				opts.Dirs = []string{dir}
			}
			if tt.configFile != "" {
				t.Setenv(koanflib.EnvConfigFilePrefix+"svc", filepath.Join(t.TempDir(), tt.configFile))
			}
			if tt.secretVar != "" {
				t.Setenv(tt.secretVar, "")
				t.Setenv(tt.secretVar+"_FILE", filepath.Join(t.TempDir(), "nope"))
			}
			_, err := koanflib.Load(opts)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantSubstr) {
				t.Fatalf("error %q does not contain %q", err, tt.wantSubstr)
			}
		})
	}
}

func TestLoadValidation(t *testing.T) {
	t.Parallel()

	_, err := koanflib.Load(koanflib.Options[testConfig]{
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
	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("error does not wrap os.ErrInvalid: %v", err)
	}
}
