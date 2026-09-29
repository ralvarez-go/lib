package termkit

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// NarrowWidth is the terminal width (in columns) below which termkit's screens
// show compact hints, so a footer or help line does not wrap on a small
// terminal.
const NarrowWidth = 60

// PadRight pads s to visual width n, correctly handling ANSI escape codes: an
// already-styled string keeps its escapes and only the visible width is
// measured.
func PadRight(s string, n int) string {
	w := lipgloss.Width(s)
	if w >= n {
		return s
	}
	return s + strings.Repeat(" ", n-w)
}

// MaxWidth returns the visual width of the longest string in items, ANSI-aware.
func MaxWidth(items []string) int {
	w := 0
	for _, s := range items {
		if vw := lipgloss.Width(s); vw > w {
			w = vw
		}
	}
	return w
}

// Width returns the visual width of s, ANSI-aware.
func Width(s string) int {
	return lipgloss.Width(s)
}

// IsNarrow reports whether width is below NarrowWidth, so a screen can collapse
// its longer hints.
func IsNarrow(width int) bool {
	return width < NarrowWidth
}
