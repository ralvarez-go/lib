package config_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"go.ralva.dev/lib/config"
)

func TestAppConfigDirUsesXDG(t *testing.T) {
	base := t.TempDir()
	t.Setenv(config.XDGConfigHomeEnv, base)
	got, err := config.AppConfigDir("rdk")
	if err != nil {
		t.Fatalf("AppConfigDir: %v", err)
	}
	if want := filepath.Join(base, "rdk"); got != want {
		t.Errorf("AppConfigDir = %q, want %q", got, want)
	}
}

func TestAppConfigDirFallsBackToHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv(config.XDGConfigHomeEnv, "")
	t.Setenv("HOME", home)
	got, err := config.AppConfigDir("rsk")
	if err != nil {
		t.Fatalf("AppConfigDir: %v", err)
	}
	if want := filepath.Join(home, ".config", "rsk"); got != want {
		t.Errorf("AppConfigDir = %q, want %q", got, want)
	}
}

func TestAppConfigDirRequiresName(t *testing.T) {
	t.Parallel()
	if _, err := config.AppConfigDir(""); err == nil {
		t.Fatal("an empty name returned a directory")
	}
}

func TestAppConfigDirsShape(t *testing.T) {
	base := t.TempDir()
	t.Setenv(config.XDGConfigHomeEnv, base)
	dirs := config.AppConfigDirs("rdk")
	if len(dirs) != 1 || dirs[0] != filepath.Join(base, "rdk") {
		t.Fatalf("AppConfigDirs = %v", dirs)
	}
}

func TestExpandVariables(t *testing.T) {
	t.Setenv("RDK_HOME", "/srv/rdk")
	t.Setenv("RDK_EMPTY", "")
	tests := map[string]string{
		"$RDK_HOME/repos":   "/srv/rdk/repos",
		"${RDK_HOME}/repos": "/srv/rdk/repos",
		"$RDK_EMPTY/x":      "/x",
		"/plain/path":       "/plain/path",
	}
	for in, want := range tests {
		got, err := config.Expand(in)
		if err != nil {
			t.Errorf("Expand(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExpandHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for in, want := range map[string]string{
		"~":         home,
		"~/backlog": filepath.Join(home, "backlog"),
		"~user/x":   "~user/x",
	} {
		got, err := config.Expand(in)
		if err != nil {
			t.Errorf("Expand(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExpandNamesAnUnsetVariable(t *testing.T) {
	t.Parallel()
	const missing = "RDK_TEST_UNSET_9F3A"
	_, err := config.Expand("$" + missing + "/x")
	if !errors.Is(err, config.ErrUnsetVariable) {
		t.Fatalf("err = %v, want ErrUnsetVariable", err)
	}
	if got := err.Error(); !strings.Contains(got, missing) {
		t.Errorf("error %q does not name the variable", got)
	}
}
