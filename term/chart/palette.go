package chart

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/ralvarezdev/termkit"
)

// seriesColors returns the ordered palette colors a chart's data series cycle
// through. It reads termkit's live ColorXxx vars on every call (the same way
// termkit's own table status coloring does), so a termkit.SetPalette call is
// reflected in the next chart without any chart-side bookkeeping. An array
// (rather than a slice) keeps SeriesStyle allocation-free.
func seriesColors() [7]lipgloss.AdaptiveColor {
	return [7]lipgloss.AdaptiveColor{
		termkit.ColorAccent,
		termkit.ColorBrand,
		termkit.ColorInfo,
		termkit.ColorSuccess,
		termkit.ColorWarning,
		termkit.ColorDanger,
		termkit.ColorMuted,
	}
}

// SeriesStyle returns the style for the i-th data series, cycling through the
// active palette's semantic colors (accent first, muted last). i may be
// negative. When color is false it returns a plain style with no foreground,
// for NO_COLOR / non-TTY output.
func SeriesStyle(i int, color bool) lipgloss.Style {
	if !color {
		return lipgloss.NewStyle()
	}
	colors := seriesColors()
	return lipgloss.NewStyle().Foreground(colors[mod(i, len(colors))])
}

// SeriesStyles returns n series styles, cycling the palette as needed.
func SeriesStyles(n int, color bool) []lipgloss.Style {
	styles := make([]lipgloss.Style, n)
	for i := range styles {
		styles[i] = SeriesStyle(i, color)
	}
	return styles
}

// AxisStyle is the style for chart axes.
func AxisStyle(color bool) lipgloss.Style {
	if !color {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(termkit.ColorMuted)
}

// LabelStyle is the style for axis tick labels.
func LabelStyle(color bool) lipgloss.Style {
	if !color {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(termkit.ColorMuted)
}

// TitleStyle is the style for a chart's title line.
func TitleStyle(color bool) lipgloss.Style {
	if !color {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Bold(true).Foreground(termkit.ColorAccent)
}

// mod returns i mod n in [0, n) for n > 0, including for negative i.
func mod(i, n int) int {
	m := i % n
	if m < 0 {
		m += n
	}
	return m
}
