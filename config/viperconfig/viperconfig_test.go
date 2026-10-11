package viperconfig_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"

	"github.com/ralvarezdev/viperkit/viperconfig"
)

func TestRejectFileSecrets(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("auth.jwt_secret = \"oops\"\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		t.Fatalf("read config: %v", err)
	}

	if err := viperconfig.RejectFileSecrets(v, "auth.jwt_secret", "auth.seed_password"); err == nil {
		t.Fatal("expected a rejection error for a secret in the config file")
	}
	if err := viperconfig.RejectFileSecrets(v, "auth.seed_password"); err != nil {
		t.Fatalf("unexpected error for a key not in the file: %v", err)
	}
}

func TestBindEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret")
	if err := os.WriteFile(path, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	t.Setenv("VIPERKIT_TEST_BIND", "inline")
	t.Setenv("VIPERKIT_TEST_BIND_FILE", path)

	v := viper.New()
	if err := viperconfig.BindEnv(v, "auth.jwt_secret", "VIPERKIT_TEST_BIND"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := v.GetString("auth.jwt_secret"); got != "s3cret" {
		t.Fatalf("got %q, want %q", got, "s3cret")
	}
}
