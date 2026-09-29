package termkit

import (
	"fmt"
	"io"
	"strings"
)

const (
	// DividerWidth is the number of characters in Divider's line.
	DividerWidth = 48

	// Status glyphs, kept as constants so the marks and rebuildMarks share one
	// source.
	glyphSuccess = "✓"
	glyphWarn    = "⚠"
	glyphError   = "✗"
	glyphArrow   = "→"
)

// Marks for status lines: a green check, an amber warning, a red cross, and
// a muted transition arrow.
var (
	// SuccessMark is a green ✓.
	SuccessMark = SuccessStyle.Render(glyphSuccess)

	// WarnMark is an amber ⚠.
	WarnMark = WarningStyle.Render(glyphWarn)

	// ErrorMark is a red ✗.
	ErrorMark = ErrorStyle.Render(glyphError)

	// ArrowMark is a muted →.
	ArrowMark = MutedStyle.Render(glyphArrow)
)

// rebuildMarks re-renders every mark from the current styles. SetPalette calls
// it so the marks follow a palette switch instead of keeping the previous
// palette's escape codes.
func rebuildMarks() {
	SuccessMark = SuccessStyle.Render(glyphSuccess)
	WarnMark = WarningStyle.Render(glyphWarn)
	ErrorMark = ErrorStyle.Render(glyphError)
	ArrowMark = MutedStyle.Render(glyphArrow)
}

// Divider returns a muted horizontal rule DividerWidth characters wide.
func Divider() string { return DividerN(DividerWidth) }

// DividerN returns a muted horizontal rule n characters wide, or "" when n is
// not positive.
func DividerN(n int) string {
	if n <= 0 {
		return ""
	}

	return MutedStyle.Render(strings.Repeat("─", n))
}

// WriteHeader writes a bold title line followed by a Divider.
func WriteHeader(w io.Writer, title string) {
	_, _ = fmt.Fprintln(w, TitleStyle.Render(title))
	_, _ = fmt.Fprintln(w, Divider())
}

// WriteSectionHeader writes a bold title, an optional muted subtitle, and a
// Divider. subtitle may be "" to omit it.
func WriteSectionHeader(w io.Writer, title, subtitle string) {
	line := SectionHeaderStyle.Render(title)
	if subtitle != "" {
		line += "  " + MutedStyle.Render(subtitle)
	}
	_, _ = fmt.Fprintln(w, line)
	_, _ = fmt.Fprintln(w, Divider())
}

// LastRunLine formats a picker's "last run" status footer: name is the
// command that ran, err is its outcome. A non-nil err renders in
// ColorDanger; a nil err renders muted with "— ok".
func (c Capability) LastRunLine(name string, err error) string {
	if err != nil {
		return c.Danger(fmt.Sprintf("last run: %s — %s", name, err))
	}
	return c.Muted(fmt.Sprintf("last run: %s — ok", name))
}
