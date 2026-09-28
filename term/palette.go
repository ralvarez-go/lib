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

// Named palette presets. Both ship an official light+dark pair, matching
// termkit's AdaptiveColor pattern; TokyoNight is the package default.
var (
	// TokyoNight is sourced from tokyonight.nvim's own Storm (dark) and Day
	// (light) variants: https://github.com/folke/tokyonight.nvim.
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
)

// Adaptive palette, set by SetPalette (TokyoNight by default). Callers read
// these directly; use SetPalette to switch the whole package to another
// preset before any styling happens.
var (
	ColorAccent  lipgloss.AdaptiveColor
	ColorDanger  lipgloss.AdaptiveColor
	ColorWarning lipgloss.AdaptiveColor
	ColorSuccess lipgloss.AdaptiveColor
	ColorInfo    lipgloss.AdaptiveColor
	ColorBrand   lipgloss.AdaptiveColor
	ColorMuted   lipgloss.AdaptiveColor
)

// Styles built from the adaptive palette, rebuilt by SetPalette.
var (
	// TitleStyle is the style for a view's title line.
	TitleStyle lipgloss.Style

	// AccentStyle highlights titles, cursors, and the command line about to run.
	AccentStyle lipgloss.Style

	// BrandStyle marks a product name and its version.
	BrandStyle lipgloss.Style

	// SuccessStyle is the style for success lines and check marks.
	SuccessStyle lipgloss.Style

	// ErrorStyle is the style for error lines.
	ErrorStyle lipgloss.Style

	// WarningStyle is the style for warning lines.
	WarningStyle lipgloss.Style

	// HintStyle is the style for informational accents (links, source badges).
	HintStyle lipgloss.Style

	// MutedStyle is the style for secondary text, such as a successful status line.
	MutedStyle lipgloss.Style
)

// init applies the default palette once at start-up; SetPalette swaps it later.
func init() {
	SetPalette(TokyoNight)
}

// SetPalette switches every ColorXxx var and every derived StyleXxx var to p,
// so a caller can opt into an alternate preset (e.g. Catppuccin) before any
// styling happens. Call it once at process start-up, not mid-render.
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
}
