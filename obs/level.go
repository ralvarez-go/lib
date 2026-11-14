package obs

import (
	"log/slog"
	"strings"
)

// ParseLevel converts a level name to slog.Level. It ignores case and
// surrounding whitespace and accepts "warning" as an alias of "warn". An
// unrecognized or empty value is Info, so a typo never silences the logs.
func ParseLevel(value string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
