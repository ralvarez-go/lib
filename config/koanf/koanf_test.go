package koanf_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/knadh/koanf/parsers/toml/v2"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"

	koanflib "go.ralva.dev/lib/config/koanf"
)

// loadToml loads path into a fresh Koanf instance.
func loadToml(t *testing.T, path string) *koanf.Koanf {
	t.Helper()
	k := koanf.New(".")
	if err := k.Load(file.Provider(path), toml.Parser()); err != nil {
		t.Fatalf("load config: %v", err)
	}
	return k
}

func TestRejectFileSecrets(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("auth.jwt_secret = \"oops\"\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	k := loadToml(t, path)

	if err := koanflib.RejectFileSecrets(path, k, "auth.jwt_secret", "auth.seed_password"); err == nil {
		t.Fatal("expected a rejection error for a secret in the config file")
	}
	if err := koanflib.RejectFileSecrets(path, k, "auth.seed_password"); err != nil {
		t.Fatalf("unexpected error for a key not in the file: %v", err)
	}
	// A non-TOML path is never checked, so a legacy YAML deployment keeps working.
	if err := koanflib.RejectFileSecrets(filepath.Join(dir, "config.yaml"), k, "auth.jwt_secret"); err != nil {
		t.Fatalf("a non-TOML path must be ignored: %v", err)
	}
}

func TestBindEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret")
	if err := os.WriteFile(path, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	t.Setenv("KOANFLIB_TEST_BIND", "inline")
	t.Setenv("KOANFLIB_TEST_BIND_FILE", path)

	k := koanf.New(".")
	if err := koanflib.BindEnv(k, "auth.jwt_secret", "KOANFLIB_TEST_BIND"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := k.String("auth.jwt_secret"); got != "s3cret" {
		t.Fatalf("got %q, want %q", got, "s3cret")
	}
}

func TestBindEnvUnsetKeepsExisting(t *testing.T) {
	k := koanf.New(".")
	if err := k.Load(confmap.Provider(map[string]any{"auth.jwt_secret": "fromfile"}, "."), nil); err != nil {
		t.Fatalf("seed config: %v", err)
	}

	// An unset variable merges nothing.
	if err := koanflib.BindEnv(k, "auth.jwt_secret", "KOANFLIB_TEST_ABSENT"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// A set-but-empty variable merges nothing either.
	t.Setenv("KOANFLIB_TEST_EMPTY", "")
	if err := koanflib.BindEnv(k, "auth.jwt_secret", "KOANFLIB_TEST_EMPTY"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := k.String("auth.jwt_secret"); got != "fromfile" {
		t.Fatalf("got %q, want %q", got, "fromfile")
	}
}

func TestBindEnvMissingSecretFile(t *testing.T) {
	t.Setenv("KOANFLIB_TEST_MISS", "")
	t.Setenv("KOANFLIB_TEST_MISS_FILE", filepath.Join(t.TempDir(), "nope"))

	k := koanf.New(".")
	if err := koanflib.BindEnv(k, "auth.jwt_secret", "KOANFLIB_TEST_MISS"); err == nil {
		t.Fatal("expected an error for an unreadable secret file")
	}
}
