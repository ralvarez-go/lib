package termkit

import "github.com/charmbracelet/lipgloss"

// Theme is one full set of the semantic colors termkit renders with, plus the
// styles and marks derived from them. It is a plain value, passed to whatever
// renders (Capability, ResultView, the session), so two views can use
// different themes. Each color picks between a light-background and a dark-background value so
// output stays legible either way.
type Theme struct {
	// Accent is the brand accent: titles and selection.
	Accent lipgloss.AdaptiveColor

	// Danger marks errors.
	Danger lipgloss.AdaptiveColor

	// Warning marks warnings.
	Warning lipgloss.AdaptiveColor

	// Success marks successes and check marks.
	Success lipgloss.AdaptiveColor

	// Info is a neutral informational hue (links, source badges).
	Info lipgloss.AdaptiveColor

	// Brand is a secondary brand hue, for badges that sit alongside the
	// accent without competing with it.
	Brand lipgloss.AdaptiveColor

	// Muted is for secondary text: hints, descriptions, key help.
	Muted lipgloss.AdaptiveColor
}

var (
	// TokyoNight is the package default, sourced from tokyonight.nvim's own
	// Storm (dark) and Day (light) variants:
	// https://github.com/folke/tokyonight.nvim.
	TokyoNight = Theme{
		Accent:  lipgloss.AdaptiveColor{Light: "#2E7DE9", Dark: "#7AA2F7"}, // blue
		Danger:  lipgloss.AdaptiveColor{Light: "#F52A65", Dark: "#F7768E"}, // red
		Warning: lipgloss.AdaptiveColor{Light: "#8C6C3E", Dark: "#E0AF68"}, // yellow
		Success: lipgloss.AdaptiveColor{Light: "#587539", Dark: "#9ECE6A"}, // green
		Info:    lipgloss.AdaptiveColor{Light: "#007197", Dark: "#7DCFFF"}, // cyan
		Brand:   lipgloss.AdaptiveColor{Light: "#9854F1", Dark: "#BB9AF7"}, // magenta
		Muted:   lipgloss.AdaptiveColor{Light: "#848CB5", Dark: "#565F89"}, // comment
	}

	// Catppuccin is sourced from the official Latte (light) and Mocha (dark)
	// flavors: https://catppuccin.com/palette.
	Catppuccin = Theme{
		Accent:  lipgloss.AdaptiveColor{Light: "#8839EF", Dark: "#CBA6F7"}, // mauve
		Danger:  lipgloss.AdaptiveColor{Light: "#D20F39", Dark: "#F38BA8"}, // red
		Warning: lipgloss.AdaptiveColor{Light: "#FE640B", Dark: "#FAB387"}, // peach
		Success: lipgloss.AdaptiveColor{Light: "#40A02B", Dark: "#A6E3A1"}, // green
		Info:    lipgloss.AdaptiveColor{Light: "#1E66F5", Dark: "#89B4FA"}, // blue
		Brand:   lipgloss.AdaptiveColor{Light: "#EA76CB", Dark: "#F5C2E7"}, // pink
		Muted:   lipgloss.AdaptiveColor{Light: "#6C6F85", Dark: "#A6ADC8"}, // subtext0
	}
)

// OrDefault returns t, or TokyoNight when t is the zero value, so a renderer
// handed an unset Theme still draws in color instead of unstyled.
func (t Theme) OrDefault() Theme {
	if t == (Theme{}) {
		return TokyoNight
	}

	return t
}

// TitleStyle is the style for a view's title line.
func (t Theme) TitleStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(t.Accent)
}

// AccentStyle highlights titles, cursors, and the command line about to run.
func (t Theme) AccentStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(t.Accent)
}

// BrandStyle marks a product name and its version.
func (t Theme) BrandStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(t.Accent)
}

// SuccessStyle is the style for success lines and check marks.
func (t Theme) SuccessStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(t.Success)
}

// ErrorStyle is the style for error lines.
func (t Theme) ErrorStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Danger)
}

// WarningStyle is the style for warning lines.
func (t Theme) WarningStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Warning)
}

// HintStyle is the style for informational accents (links, source badges).
func (t Theme) HintStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Info)
}

// MutedStyle is the style for secondary text, such as a successful status line.
func (t Theme) MutedStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Muted)
}

// SectionHeaderStyle is the style for a section title inside a larger view.
// It is bold only, with no theme color, so it reads as a sub-heading above a
// Divider rather than competing with TitleStyle.
func (t Theme) SectionHeaderStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true)
}

// ThemeFor returns the built-in theme named name ("tokyonight", "catppuccin")
// and whether name is known. It is the one place a config string resolves to a
// Theme.
func ThemeFor(name string) (Theme, bool) {
	switch name {
	case "tokyonight":
		return TokyoNight, true
	case "catppuccin":
		return Catppuccin, true
	default:
		return Theme{}, false
	}
}

// Themes returns a copy of the built-in theme registry, keyed by the name a
// config file uses.
func Themes() map[string]Theme {
	return map[string]Theme{
		"tokyonight": TokyoNight,
		"catppuccin": Catppuccin,
	}
}

// HasDarkBackground reports whether the terminal's background is dark.
func HasDarkBackground() bool { return lipgloss.HasDarkBackground() }

// AdaptiveHex resolves c to the hex value for a dark or light background, for
// renderers that take concrete colors (e.g. a glamour style).
func AdaptiveHex(c lipgloss.AdaptiveColor, dark bool) string {
	if dark {
		return c.Dark
	}

	return c.Light
}
