package chart

import (
	"github.com/NimbleMarkets/ntcharts/sparkline"

	termformat "go.ralva.dev/lib/term/format"
)

// Spark is a series of bare values, rendered as a one-row sparkline.
type Spark struct {
	Values []float64
}

// Sparkline renders values as a sparkline; it is Spark{Values: values}.Render.
func Sparkline(values []float64, width int, capa termformat.Capability) string {
	return Spark{Values: values}.Render(width, capa)
}

// Render draws s as a single-row sparkline width columns wide, using ntcharts
// and the theme's accent color. It returns "" when there are no values, when
// width is too small, or when capa.Art is false.
func (s Spark) Render(width int, capa termformat.Capability) string {
	if len(s.Values) == 0 || width < minChartDim || !capa.Art {
		return ""
	}
	m := sparkline.New(width, 1, sparkline.WithStyle(SeriesStyle(0, capa)))
	m.PushAll(s.Values)
	m.Draw()
	return m.View()
}
