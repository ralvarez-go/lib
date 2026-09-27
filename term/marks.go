package termkit

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// DividerWidth is the number of characters in Divider's line.
const DividerWidth = 48

// Divider returns a muted horizontal rule DividerWidth characters wide.
func Divider() string {
	return MutedStyle.Render(strings.Repeat("─", DividerWidth))
}

// WriteHeader writes a bold title line followed by a Divider.
func WriteHeader(w io.Writer, title string) {
	_, _ = fmt.Fprintln(w, TitleStyle.Render(title))
	_, _ = fmt.Fprintln(w, Divider())
}

// WriteSectionHeader writes a bold title, an optional muted subtitle, and a
// Divider. subtitle may be "" to omit it.
func WriteSectionHeader(w io.Writer, title, subtitle string) {
	line := lipgloss.NewStyle().Bold(true).Render(title)
	if subtitle != "" {
		line += "  " + MutedStyle.Render(subtitle)
	}
	_, _ = fmt.Fprintln(w, line)
	_, _ = fmt.Fprintln(w, Divider())
}

// Marks for status lines: a green check, an amber warning, a red cross, and
// a muted transition arrow.
var (
	// SuccessMark is a green ✓.
	SuccessMark = SuccessStyle.Render("✓")

	// WarnMark is an amber ⚠.
	WarnMark = WarningStyle.Render("⚠")

	// ErrorMark is a red ✗.
	ErrorMark = ErrorStyle.Render("✗")

	// ArrowMark is a muted →.
	ArrowMark = MutedStyle.Render("→")
)

// LastRunLine formats a picker's "last run" status footer: name is the
// command that ran, err is its outcome. A non-nil err renders in
// ColorDanger; a nil err renders muted with "— ok".
func (c Capability) LastRunLine(name string, err error) string {
	if err != nil {
		return c.Paint(fmt.Sprintf("last run: %s — %s", name, err), lipgloss.NewStyle().Foreground(ColorDanger))
	}
	return c.Muted(fmt.Sprintf("last run: %s — ok", name))
}
