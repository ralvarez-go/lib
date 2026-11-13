package termkit

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
)

// Capability describes what the current terminal can render: whether color is
// wanted, whether ASCII art is appropriate, and the terminal width at
// start-up. It is decided once, not re-checked per call, so a single process
// renders consistently even if something changes stdout mid-run.
type Capability struct {
	// Theme colors what the capability paints (zero: TokyoNight).
	Theme Theme
	Color bool
	Art   bool
	Width int
}

// ColorMode decides whether color output is active: auto follows the terminal,
// always forces it on, never forces it off.
type ColorMode int

const (
	// ColorAuto enables color when stdout is a terminal (or forceColor is set).
	ColorAuto ColorMode = iota

	// ColorAlways enables color unconditionally (unless noColor is set).
	ColorAlways

	// ColorNever disables color.
	ColorNever
)

// IsTTY reports whether os.Stdout is an interactive terminal.
func IsTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// IsDumbTerminal reports whether the terminal declares itself dumb (TERM=dumb),
// which means it can render no ANSI at all.
func IsDumbTerminal() bool {
	return os.Getenv("TERM") == "dumb"
}

// String returns the mode's config spelling.
func (m ColorMode) String() string {
	switch m {
	case ColorAlways:
		return "always"
	case ColorNever:
		return "never"
	default:
		return "auto"
	}
}

// ParseColorMode maps "auto", "always", or "never" (case-insensitive; "" is
// auto) to a ColorMode. Anything else is an error.
func ParseColorMode(mode string) (ColorMode, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "auto":
		return ColorAuto, nil
	case "always":
		return ColorAlways, nil
	case "never":
		return ColorNever, nil
	default:
		return ColorAuto, fmt.Errorf("unknown color mode %q", mode)
	}
}

// ColorEnabled reports whether color output should be active for mode: noColor
// wins over everything, ColorAlways/ColorNever force the answer, and ColorAuto
// follows forceColor and the terminal. ParseColorMode turns a config string
// ("auto", "always", "never") into a ColorMode.
func ColorEnabled(mode ColorMode, noColor, forceColor bool) bool {
	if noColor {
		return false
	}
	switch mode {
	case ColorAlways:
		return true
	case ColorNever:
		return false
	default:
		return forceColor || IsTTY()
	}
}

// NewCapability builds a Capability for the current process. color is the
// caller's already-resolved color decision (e.g. from ColorEnabled) — this
// keeps Capability decoupled from any one color-flag signature. Art requires
// a real stdout terminal and TERM != "dumb" (a wide pipe should still get
// plain text). Width comes from term.GetSize and is 0 when it can't be read.
func NewCapability(color bool) Capability {
	capa := Capability{Theme: TokyoNight, Color: color, Art: IsTTY() && os.Getenv("TERM") != "dumb"}
	if width, _, err := term.GetSize(os.Stdout.Fd()); err == nil {
		capa.Width = width
	}
	return capa
}

// ActiveTheme is the capability's theme, or TokyoNight when none is set.
func (c Capability) ActiveTheme() Theme { return c.Theme.OrDefault() }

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
	return c.Paint(text, lipgloss.NewStyle().Bold(bold).Foreground(c.ActiveTheme().Accent))
}

// Muted paints secondary text.
func (c Capability) Muted(text string) string {
	return c.Paint(text, lipgloss.NewStyle().Foreground(c.ActiveTheme().Muted))
}

// Bold paints text in bold.
func (c Capability) Bold(text string) string {
	return c.Paint(text, lipgloss.NewStyle().Bold(true))
}

// Success paints text in the success color.
func (c Capability) Success(text string) string {
	return c.Paint(text, lipgloss.NewStyle().Foreground(c.ActiveTheme().Success))
}

// Warning paints text in the warning color.
func (c Capability) Warning(text string) string {
	return c.Paint(text, lipgloss.NewStyle().Foreground(c.ActiveTheme().Warning))
}

// Danger paints text in the danger color.
func (c Capability) Danger(text string) string {
	return c.Paint(text, lipgloss.NewStyle().Foreground(c.ActiveTheme().Danger))
}

// Center places block in the middle of width columns, as a unit, so a
// multi-row block keeps its own alignment.
func (c Capability) Center(block string, width int) string {
	return lipgloss.PlaceHorizontal(width, lipgloss.Center, block)
}
