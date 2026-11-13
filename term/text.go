package termkit

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// NarrowWidth is the terminal width (in columns) below which termkit's screens
// show compact hints, so a footer or help line does not wrap on a small
// terminal.
const NarrowWidth = 60

// PadRight pads s to visual width n, correctly handling ANSI escape codes: an
// already-styled string keeps its escapes and only the visible width is
// measured.
//
// Deprecated: no caller in the workspace; use lipgloss.Width and strings.Repeat.
func PadRight(s string, n int) string {
	w := lipgloss.Width(s)
	if w >= n {
		return s
	}
	return s + strings.Repeat(" ", n-w)
}

// MaxWidth returns the visual width of the longest string in items, ANSI-aware.
//
// Deprecated: no caller in the workspace; take the maximum of lipgloss.Width.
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

// PadLeft pads s on the left with spaces to visual width n, ANSI-aware.
//
// Deprecated: no caller in the workspace; use lipgloss.Width and strings.Repeat.
func PadLeft(s string, n int) string {
	w := lipgloss.Width(s)
	if w >= n {
		return s
	}

	return strings.Repeat(" ", n-w) + s
}

// Truncate shortens s to at most n visual columns, ANSI-aware, ending a
// shortened string with an ellipsis. A string already within n is unchanged,
// and a non-positive n yields "".
func Truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= n {
		return s
	}

	return ansi.Truncate(s, n, "…")
}

// Wrap word-wraps s to n visual columns, ANSI-aware, keeping existing line
// breaks. A non-positive n leaves s unchanged.
//
// Deprecated: no caller in the workspace; use ansi.Wordwrap from
// github.com/charmbracelet/x/ansi.
func Wrap(s string, n int) string {
	if n <= 0 {
		return s
	}

	return ansi.Wordwrap(s, n, "")
}
