package pgtest

import (
	"testing"
	"time"
)

func TestConfigWithDefaults(t *testing.T) {
	t.Parallel()

	got := Config{}.withDefaults()
	if got.Image != "postgres:18-alpine" {
		t.Fatalf("Image = %q, want postgres:18-alpine", got.Image)
	}
	if got.Database != "test" || got.User != "test" || got.Password != "test" {
		t.Fatalf("credentials not defaulted: %+v", got)
	}
	if got.StartupTimeout != 30*time.Second {
		t.Fatalf("StartupTimeout = %v", got.StartupTimeout)
	}
}

func TestConfigWithDefaultsKeepsExplicit(t *testing.T) {
	t.Parallel()

	in := Config{Image: "x", Database: "d", User: "u", Password: "p", StartupTimeout: time.Minute}
	if got := in.withDefaults(); got.Image != in.Image || got.Database != "d" || got.User != "u" ||
		got.Password != "p" ||
		got.StartupTimeout != time.Minute {
		t.Fatalf("explicit values overwritten: %+v", got)
	}
}
