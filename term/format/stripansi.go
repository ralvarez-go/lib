package format

import "regexp"

// ansiEscapePattern matches an SGR ANSI escape sequence (color, bold, …).
var ansiEscapePattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

// StripANSI removes any ANSI escape sequences from s. bubbles/table measures the
// length of a cell, so a styled header has to be stripped before it is measured;
// table renderers pass their own titles through this so a caller can style them
// safely after its own truncation, so table/header content is shown plain.
func StripANSI(s string) string {
	return ansiEscapePattern.ReplaceAllString(s, "")
}
