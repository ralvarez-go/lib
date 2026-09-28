package chart

import (
	"github.com/NimbleMarkets/ntcharts/sparkline"

	"github.com/ralvarezdev/termkit"
)

// Sparkline renders values as a single-row sparkline width columns wide, using
// ntcharts and the accent color. It returns "" when there are no values, when
// width is too small, or when cap.Art is false.
func Sparkline(values []float64, width int, cap termkit.Capability) string {
	if len(values) == 0 || width < minChartDim || !cap.Art {
		return ""
	}
	m := sparkline.New(width, 1, sparkline.WithStyle(SeriesStyle(0, cap.Color)))
	m.PushAll(values)
	m.Draw()
	return m.View()
}
