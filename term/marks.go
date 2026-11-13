package termkit

import (
	"fmt"
	"io"
	"strings"
)

const (
	// DividerWidth is the number of characters in Divider's line.
	DividerWidth = 48

	// Status glyphs the theme's marks render.
	glyphSuccess = "✓"
	glyphWarn    = "⚠"
	glyphError   = "✗"
	glyphArrow   = "→"
)

// SuccessMark is a green ✓.
func (t Theme) SuccessMark() string { return t.SuccessStyle().Render(glyphSuccess) }

// WarnMark is an amber ⚠.
func (t Theme) WarnMark() string { return t.WarningStyle().Render(glyphWarn) }

// ErrorMark is a red ✗.
func (t Theme) ErrorMark() string { return t.ErrorStyle().Render(glyphError) }

// ArrowMark is a muted →.
func (t Theme) ArrowMark() string { return t.MutedStyle().Render(glyphArrow) }

// Divider returns a muted horizontal rule DividerWidth characters wide.
func (t Theme) Divider() string { return t.DividerN(DividerWidth) }

// DividerN returns a muted horizontal rule n characters wide, or "" when n is
// not positive.
func (t Theme) DividerN(n int) string {
	if n <= 0 {
		return ""
	}

	return t.MutedStyle().Render(strings.Repeat("─", n))
}

// WriteHeader writes a bold title line followed by a Divider.
func (t Theme) WriteHeader(w io.Writer, title string) {
	_, _ = fmt.Fprintln(w, t.TitleStyle().Render(title))
	_, _ = fmt.Fprintln(w, t.Divider())
}

// WriteSectionHeader writes a bold title, an optional muted subtitle, and a
// Divider. subtitle may be "" to omit it.
func (t Theme) WriteSectionHeader(w io.Writer, title, subtitle string) {
	line := t.SectionHeaderStyle().Render(title)
	if subtitle != "" {
		line += "  " + t.MutedStyle().Render(subtitle)
	}
	_, _ = fmt.Fprintln(w, line)
	_, _ = fmt.Fprintln(w, t.Divider())
}

// LastRunLine formats a picker's "last run" status footer: name is the
// command that ran, err is its outcome. A non-nil err renders in
// the danger color; a nil err renders muted with "— ok".
func (c Capability) LastRunLine(name string, err error) string {
	if err != nil {
		return c.Danger(fmt.Sprintf("last run: %s — %s", name, err))
	}
	return c.Muted(fmt.Sprintf("last run: %s — ok", name))
}
