package envconfig_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ralvarezdev/viperkit/envconfig"
)

const key = "ENVCONFIG_TEST_VALUE"

func TestString(t *testing.T) {
	tests := []struct {
		name, value, want string
		set               bool
	}{
		{name: "unset", want: "fb"},
		{name: "blank", set: true, value: "   ", want: "fb"},
		{name: "trimmed", set: true, value: "  hello \n", want: "hello"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set {
				t.Setenv(key, tt.value)
			}
			if got := envconfig.String(key, "fb"); got != tt.want {
				t.Fatalf("String = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInt(t *testing.T) {
	tests := []struct {
		name, value string
		want        int
	}{
		{"unset", "", 9},
		{"positive", "42", 42},
		{"padded", " 7 ", 7},
		{"zero falls back", "0", 9},
		{"negative falls back", "-3", 9},
		{"unparsable falls back", "ten", 9},
		{"float falls back", "1.5", 9},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(key, tt.value)
			if got := envconfig.Int(key, 9); got != tt.want {
				t.Fatalf("Int(%q) = %d, want %d", tt.value, got, tt.want)
			}
		})
	}
}

func TestNonNegativeInt(t *testing.T) {
	tests := []struct {
		name, value string
		want        int
	}{
		{"unset", "", 9},
		{"positive", "42", 42},
		{"zero is real", "0", 0},
		{"negative falls back", "-1", 9},
		{"unparsable falls back", "x", 9},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(key, tt.value)
			if got := envconfig.NonNegativeInt(key, 9); got != tt.want {
				t.Fatalf("NonNegativeInt(%q) = %d, want %d", tt.value, got, tt.want)
			}
		})
	}
}

func TestDuration(t *testing.T) {
	tests := []struct {
		name, value string
		want        time.Duration
	}{
		{"unset", "", time.Minute},
		{"parsed", "90s", 90 * time.Second},
		{"padded", " 2h ", 2 * time.Hour},
		{"zero falls back", "0s", time.Minute},
		{"negative falls back", "-5m", time.Minute},
		{"bare number falls back", "30", time.Minute},
		{"garbage falls back", "soon", time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(key, tt.value)
			if got := envconfig.Duration(key, time.Minute); got != tt.want {
				t.Fatalf("Duration(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestBool(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"", false}, {"1", true}, {"true", true}, {"TRUE", true}, {" yes ", true}, {"On", true},
		{"0", false}, {"false", false}, {"no", false}, {"2", false}, {"enabled", false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Setenv(key, tt.value)
			if got := envconfig.Bool(key); got != tt.want {
				t.Fatalf("Bool(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestList(t *testing.T) {
	tests := []struct {
		name, value string
		want        []string
	}{
		{"unset", "", nil},
		{"blank entries dropped", " , ,", nil},
		{"trimmed", " a, b ,,c ", []string{"a", "b", "c"}},
		{"single", "10.0.0.0/8", []string{"10.0.0.0/8"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(key, tt.value)
			if got := envconfig.List(key); !slices.Equal(got, tt.want) {
				t.Fatalf("List(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func writeSecret(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestSecret(t *testing.T) {
	t.Run("unset is empty without error", func(t *testing.T) {
		t.Setenv(key, "")
		got, err := envconfig.Secret(key)
		if err != nil || got != "" {
			t.Fatalf("Secret = %q, %v", got, err)
		}
	})
	t.Run("inline value is trimmed", func(t *testing.T) {
		t.Setenv(key, "  inline \n")
		got, err := envconfig.Secret(key)
		if err != nil || got != "inline" {
			t.Fatalf("Secret = %q, %v", got, err)
		}
	})
	t.Run("file wins over the inline value", func(t *testing.T) {
		t.Setenv(key, "inline")
		t.Setenv(key+"_FILE", writeSecret(t, "  from-file\r\n"))
		got, err := envconfig.Secret(key)
		if err != nil || got != "from-file" {
			t.Fatalf("Secret = %q, %v", got, err)
		}
	})
	t.Run("a blank _FILE falls back to the inline value", func(t *testing.T) {
		t.Setenv(key, "inline")
		t.Setenv(key+"_FILE", "  ")
		got, err := envconfig.Secret(key)
		if err != nil || got != "inline" {
			t.Fatalf("Secret = %q, %v", got, err)
		}
	})
	t.Run("an empty file is an empty secret, not the inline value", func(t *testing.T) {
		t.Setenv(key, "inline")
		t.Setenv(key+"_FILE", writeSecret(t, "\n"))
		got, err := envconfig.Secret(key)
		if err != nil || got != "" {
			t.Fatalf("Secret = %q, %v", got, err)
		}
	})
	t.Run("an unreadable _FILE fails closed even with an inline value", func(t *testing.T) {
		t.Setenv(key, "inline")
		t.Setenv(key+"_FILE", filepath.Join(t.TempDir(), "missing"))
		got, err := envconfig.Secret(key)
		if err == nil || got != "" {
			t.Fatalf("Secret = %q, %v, want an error and no value", got, err)
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("err = %v, want it to wrap os.ErrNotExist", err)
		}
	})
	t.Run("a directory as _FILE fails closed", func(t *testing.T) {
		t.Setenv(key+"_FILE", t.TempDir())
		if _, err := envconfig.Secret(key); err == nil {
			t.Fatal("want an error for a directory")
		}
	})
}

func TestSecrets(t *testing.T) {
	t.Run("collects every failure and returns empty for them", func(t *testing.T) {
		t.Setenv("ENVCONFIG_A_FILE", filepath.Join(t.TempDir(), "gone"))
		t.Setenv("ENVCONFIG_B_FILE", filepath.Join(t.TempDir(), "gone"))
		t.Setenv("ENVCONFIG_C", "ok")

		var s envconfig.Secrets
		a, b, c := s.Get("ENVCONFIG_A"), s.Get("ENVCONFIG_B"), s.Get("ENVCONFIG_C")
		if a != "" || b != "" || c != "ok" {
			t.Fatalf("values = %q %q %q", a, b, c)
		}
		err := s.Err()
		if err == nil {
			t.Fatal("want a joined error")
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("err = %v, want os.ErrNotExist inside", err)
		}
	})
	t.Run("no failures is a nil error", func(t *testing.T) {
		t.Setenv("ENVCONFIG_UNSET", "")
		var s envconfig.Secrets
		_ = s.Get("ENVCONFIG_UNSET")
		if err := s.Err(); err != nil {
			t.Fatalf("Err = %v", err)
		}
	})
}
