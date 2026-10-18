package viperkit_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ralvarezdev/viperkit"
)

const testVar = "VIPERKIT_TEST_SECRET"

func TestResolveFileSecret(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret")
	if err := os.WriteFile(path, []byte("from-file\n"), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	t.Run("reads <VAR>_FILE into <VAR>, trimming the trailing newline", func(t *testing.T) {
		t.Setenv(testVar, "inline")
		t.Setenv(viperkit.FileSecretName(testVar), path)

		ok, err := viperkit.ResolveFileSecret(testVar)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !ok {
			t.Fatal("expected the file to be used")
		}
		if got := os.Getenv(testVar); got != "from-file" {
			t.Fatalf("got %q, want %q", got, "from-file")
		}
	})

	t.Run("an unset <VAR>_FILE leaves the inline value alone", func(t *testing.T) {
		t.Setenv(testVar, "inline")
		t.Setenv(viperkit.FileSecretName(testVar), "")

		ok, err := viperkit.ResolveFileSecret(testVar)
		if err != nil || ok {
			t.Fatalf("ok=%v err=%v, want false, nil", ok, err)
		}
		if got := os.Getenv(testVar); got != "inline" {
			t.Fatalf("got %q, want %q", got, "inline")
		}
	})

	t.Run("a set but unreadable file is an error", func(t *testing.T) {
		t.Setenv(viperkit.FileSecretName(testVar), filepath.Join(dir, "missing"))

		if _, err := viperkit.ResolveFileSecret(testVar); err == nil {
			t.Fatal("expected an error for a missing file")
		}
	})
}

func TestResolveFileSecrets(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret")
	if err := os.WriteFile(path, []byte("value\n"), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	t.Setenv("VIPERKIT_TEST_A", "")
	t.Setenv(viperkit.FileSecretName("VIPERKIT_TEST_A"), path)
	t.Setenv("VIPERKIT_TEST_B", "")

	if err := viperkit.ResolveFileSecrets("VIPERKIT_TEST_A", "VIPERKIT_TEST_B"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := os.Getenv("VIPERKIT_TEST_A"); got != "value" {
		t.Fatalf("VIPERKIT_TEST_A = %q, want %q", got, "value")
	}
	if got := os.Getenv("VIPERKIT_TEST_B"); got != "" {
		t.Fatalf("VIPERKIT_TEST_B = %q, want empty", got)
	}
}

func TestFileSecretName(t *testing.T) {
	t.Parallel()

	if got, want := viperkit.FileSecretName("FOO"), "FOO_FILE"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestReadFileSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte("from-file\r\n"), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	t.Run("returns the trimmed contents and leaves the environment alone", func(t *testing.T) {
		t.Setenv(testVar, "inline")
		t.Setenv(viperkit.FileSecretName(testVar), path)

		got, ok, err := viperkit.ReadFileSecret(testVar)
		if err != nil || !ok || got != "from-file" {
			t.Fatalf("got %q ok=%v err=%v", got, ok, err)
		}
		if env := os.Getenv(testVar); env != "inline" {
			t.Fatalf("environment changed to %q", env)
		}
	})

	t.Run("an unset or blank file variable is a no-op", func(t *testing.T) {
		t.Setenv(viperkit.FileSecretName(testVar), "  ")

		got, ok, err := viperkit.ReadFileSecret(testVar)
		if err != nil || ok || got != "" {
			t.Fatalf("got %q ok=%v err=%v", got, ok, err)
		}
	})

	t.Run("a set but unreadable file is an error", func(t *testing.T) {
		t.Setenv(viperkit.FileSecretName(testVar), filepath.Join(t.TempDir(), "missing"))

		if _, ok, err := viperkit.ReadFileSecret(testVar); err == nil || ok {
			t.Fatalf("ok=%v err=%v, want an error", ok, err)
		}
	})
}
