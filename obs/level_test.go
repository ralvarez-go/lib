package obs_test

import (
	"log/slog"
	"testing"

	"go.ralva.dev/lib/obs"
)

func TestParseLevel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		want  slog.Level
	}{
		{"debug", "debug", slog.LevelDebug},
		{"info", "info", slog.LevelInfo},
		{"warn", "warn", slog.LevelWarn},
		{"warning alias", "warning", slog.LevelWarn},
		{"error", "error", slog.LevelError},
		{"upper case", "WARN", slog.LevelWarn},
		{"mixed case", "Warning", slog.LevelWarn},
		{"whitespace", " error ", slog.LevelError},
		{"empty", "", slog.LevelInfo},
		{"unknown", "verbose", slog.LevelInfo},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := obs.ParseLevel(tc.value); got != tc.want {
				t.Fatalf("ParseLevel(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}
