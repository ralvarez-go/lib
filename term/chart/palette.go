package chart

import (
	"github.com/charmbracelet/lipgloss"

	termformat "go.ralva.dev/lib/term/format"
)

// seriesColors returns the ordered theme colors a chart's data series cycle
// through. An array (rather than a slice) keeps SeriesStyle allocation-free.
func seriesColors(theme termformat.Theme) [7]lipgloss.AdaptiveColor {
	return [7]lipgloss.AdaptiveColor{
		theme.Accent,
		theme.Brand,
		theme.Info,
		theme.Success,
		theme.Warning,
		theme.Danger,
		theme.Muted,
	}
}

// SeriesStyle returns the style for the i-th data series, cycling through the
// capability theme's semantic colors (accent first, muted last). i may be
// negative. When capa.Color is false it returns a plain style with no
// foreground, for NO_COLOR / non-TTY output.
func SeriesStyle(i int, capa termformat.Capability) lipgloss.Style {
	if !capa.Color {
		return lipgloss.NewStyle()
	}
	colors := seriesColors(capa.ActiveTheme())
	return lipgloss.NewStyle().Foreground(colors[mod(i, len(colors))])
}

// SeriesStyles returns n series styles, cycling the theme as needed.
func SeriesStyles(n int, capa termformat.Capability) []lipgloss.Style {
	styles := make([]lipgloss.Style, n)
	for i := range styles {
		styles[i] = SeriesStyle(i, capa)
	}
	return styles
}

// AxisStyle is the style for chart axes.
func AxisStyle(capa termformat.Capability) lipgloss.Style {
	if !capa.Color {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(capa.ActiveTheme().Muted)
}

// LabelStyle is the style for axis tick labels.
func LabelStyle(capa termformat.Capability) lipgloss.Style {
	if !capa.Color {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(capa.ActiveTheme().Muted)
}

// TitleStyle is the style for a chart's title line.
func TitleStyle(capa termformat.Capability) lipgloss.Style {
	if !capa.Color {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Bold(true).Foreground(capa.ActiveTheme().Accent)
}

// mod returns i mod n in [0, n) for n > 0, including for negative i.
func mod(i, n int) int {
	m := i % n
	if m < 0 {
		m += n
	}
	return m
}
