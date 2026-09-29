package termkit

import "github.com/charmbracelet/lipgloss"

// Palette is one full set of the semantic colors termkit renders with. Each
// field picks between a light-background and a dark-background value so
// output stays legible either way.
type Palette struct {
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
	TokyoNight = Palette{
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
	Catppuccin = Palette{
		Accent:  lipgloss.AdaptiveColor{Light: "#8839EF", Dark: "#CBA6F7"}, // mauve
		Danger:  lipgloss.AdaptiveColor{Light: "#D20F39", Dark: "#F38BA8"}, // red
		Warning: lipgloss.AdaptiveColor{Light: "#FE640B", Dark: "#FAB387"}, // peach
		Success: lipgloss.AdaptiveColor{Light: "#40A02B", Dark: "#A6E3A1"}, // green
		Info:    lipgloss.AdaptiveColor{Light: "#1E66F5", Dark: "#89B4FA"}, // blue
		Brand:   lipgloss.AdaptiveColor{Light: "#EA76CB", Dark: "#F5C2E7"}, // pink
		Muted:   lipgloss.AdaptiveColor{Light: "#6C6F85", Dark: "#A6ADC8"}, // subtext0
	}

	// ColorAccent is the adaptive accent color: titles and selection.
	ColorAccent = TokyoNight.Accent

	// ColorDanger is the adaptive danger color: errors.
	ColorDanger = TokyoNight.Danger

	// ColorWarning is the adaptive warning color.
	ColorWarning = TokyoNight.Warning

	// ColorSuccess is the adaptive success color: check marks.
	ColorSuccess = TokyoNight.Success

	// ColorInfo is the adaptive informational color: links, source badges.
	ColorInfo = TokyoNight.Info

	// ColorBrand is the adaptive secondary brand color.
	ColorBrand = TokyoNight.Brand

	// ColorMuted is the adaptive muted color: secondary text.
	ColorMuted = TokyoNight.Muted

	// TitleStyle is the style for a view's title line.
	TitleStyle = lipgloss.NewStyle().Bold(true).Foreground(ColorAccent)

	// AccentStyle highlights titles, cursors, and the command line about to run.
	AccentStyle = lipgloss.NewStyle().Bold(true).Foreground(ColorAccent)

	// BrandStyle marks a product name and its version.
	BrandStyle = lipgloss.NewStyle().Bold(true).Foreground(ColorAccent)

	// SuccessStyle is the style for success lines and check marks.
	SuccessStyle = lipgloss.NewStyle().Bold(true).Foreground(ColorSuccess)

	// ErrorStyle is the style for error lines.
	ErrorStyle = lipgloss.NewStyle().Foreground(ColorDanger)

	// WarningStyle is the style for warning lines.
	WarningStyle = lipgloss.NewStyle().Foreground(ColorWarning)

	// HintStyle is the style for informational accents (links, source badges).
	HintStyle = lipgloss.NewStyle().Foreground(ColorInfo)

	// MutedStyle is the style for secondary text, such as a successful status line.
	MutedStyle = lipgloss.NewStyle().Foreground(ColorMuted)

	// SectionHeaderStyle is the style for a section title inside a larger view.
	// It is bold only, with no palette color, so it reads as a sub-heading above
	// a Divider rather than competing with TitleStyle.
	SectionHeaderStyle = lipgloss.NewStyle().Bold(true)
)

// SetPalette switches every ColorXxx var and every derived StyleXxx var to p,
// so a caller can opt into an alternate preset (e.g. Catppuccin) before any
// styling happens. It also rebuilds the status marks so they follow the new
// palette. Call it once at process start-up, not mid-render.
func SetPalette(p Palette) {
	ColorAccent = p.Accent
	ColorDanger = p.Danger
	ColorWarning = p.Warning
	ColorSuccess = p.Success
	ColorInfo = p.Info
	ColorBrand = p.Brand
	ColorMuted = p.Muted

	TitleStyle = lipgloss.NewStyle().Bold(true).Foreground(ColorAccent)
	AccentStyle = lipgloss.NewStyle().Bold(true).Foreground(ColorAccent)
	BrandStyle = lipgloss.NewStyle().Bold(true).Foreground(ColorAccent)
	SuccessStyle = lipgloss.NewStyle().Bold(true).Foreground(ColorSuccess)
	ErrorStyle = lipgloss.NewStyle().Foreground(ColorDanger)
	WarningStyle = lipgloss.NewStyle().Foreground(ColorWarning)
	HintStyle = lipgloss.NewStyle().Foreground(ColorInfo)
	MutedStyle = lipgloss.NewStyle().Foreground(ColorMuted)
	SectionHeaderStyle = lipgloss.NewStyle().Bold(true)

	rebuildMarks()
}

// PaletteFor returns the built-in palette named name ("tokyonight",
// "catppuccin") and whether name is known. It is the one place a config string
// resolves to a Palette.
func PaletteFor(name string) (Palette, bool) {
	switch name {
	case "tokyonight":
		return TokyoNight, true
	case "catppuccin":
		return Catppuccin, true
	default:
		return Palette{}, false
	}
}

// Palettes returns a copy of the built-in palette registry, keyed by the name a
// config file uses.
func Palettes() map[string]Palette {
	return map[string]Palette{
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
