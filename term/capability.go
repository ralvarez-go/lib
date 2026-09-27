package termkit

import (
	"os"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
)

// Capability describes what the current terminal can render: whether color is
// wanted, whether ASCII art is appropriate, and the terminal width at
// start-up. It is decided once, not re-checked per call, so a single process
// renders consistently even if something changes stdout mid-run.
type Capability struct {
	Color bool
	Art   bool
	Width int
}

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

// NewCapability builds a Capability for the current process. color is the
// caller's already-resolved color decision (e.g. from ColorEnabled) — this
// keeps Capability decoupled from any one color-flag signature. Art requires
// a real stdout terminal and TERM != "dumb" (a wide pipe should still get
// plain text). Width comes from term.GetSize and is 0 when it can't be read.
func NewCapability(color bool) Capability {
	capa := Capability{Color: color, Art: IsTTY() && os.Getenv("TERM") != "dumb"}
	if width, _, err := term.GetSize(os.Stdout.Fd()); err == nil {
		capa.Width = width
	}
	return capa
}

// Paint applies style to text, only when color is wanted; otherwise it
// returns text unchanged.
func (c Capability) Paint(text string, style lipgloss.Style) string {
	if !c.Color {
		return text
	}
	return style.Render(text)
}

// Accent paints text in the accent color, bold when asked.
func (c Capability) Accent(text string, bold bool) string {
	return c.Paint(text, lipgloss.NewStyle().Bold(bold).Foreground(ColorAccent))
}

// Muted paints secondary text.
func (c Capability) Muted(text string) string {
	return c.Paint(text, lipgloss.NewStyle().Foreground(ColorMuted))
}

// Center places block in the middle of width columns, as a unit, so a
// multi-row block keeps its own alignment.
func (c Capability) Center(block string, width int) string {
	return lipgloss.PlaceHorizontal(width, lipgloss.Center, block)
}
