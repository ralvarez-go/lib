package termkit

import "os"

// IsTTY reports whether os.Stdout is an interactive terminal.
func IsTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// ColorEnabled resolves whether color output should be active. mode is "auto",
// "always", or "never"; noColor/forceColor come from the caller's config (which
// centralizes NO_COLOR/FORCE_COLOR detection).
func ColorEnabled(mode string, noColor, forceColor bool) bool {
	if noColor {
		return false
	}
	switch mode {
	case "always":
		return true
	case "never":
		return false
	default: // auto
		return forceColor || IsTTY()
	}
}
