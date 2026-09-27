package termkit

import "github.com/charmbracelet/lipgloss"

// Adaptive palette. Each color picks between a light-background and a
// dark-background value so output stays legible either way.
var (
	// ColorAccent is the brand accent: titles and selection.
	ColorAccent = lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#2DD4BF"}

	// ColorDanger marks errors.
	ColorDanger = lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"}

	// ColorWarning marks warnings.
	ColorWarning = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"}

	// ColorSuccess marks successes and check marks.
	ColorSuccess = lipgloss.AdaptiveColor{Light: "#16A34A", Dark: "#4ADE80"}

	// ColorInfo is a neutral informational hue (links, source badges).
	ColorInfo = lipgloss.AdaptiveColor{Light: "#2563EB", Dark: "#60A5FA"}

	// ColorBrand is a secondary brand hue, for badges that sit alongside the
	// accent without competing with it.
	ColorBrand = lipgloss.AdaptiveColor{Light: "#7C3AED", Dark: "#A78BFA"}

	// ColorMuted is for secondary text: hints, descriptions, key help.
	ColorMuted = lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#A1A1AA"}
)

// Styles built from the adaptive palette.
var (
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
)
