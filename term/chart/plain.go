package chart

import (
	"github.com/guptarohit/asciigraph"

	termformat "go.ralva.dev/lib/term/format"
)

// Plain renders c as a line chart width columns wide using asciigraph, for
// non-art output such as pipes, CI logs, or a --format text path. It ignores
// capa.Art — it is the fallback for terminals where Line returns "" — and only
// emits color when capa.Color is true: series legends carry ANSI resets, so
// they are omitted when color is off to keep piped output escape-free. It
// returns "" when there is no data or width is too small.
func (c Chart) Plain(width int, capa termformat.Capability) string {
	series := nonEmptySeries(c.Series)
	if len(series) == 0 || width < minChartDim {
		return ""
	}

	data := make([][]float64, len(series))
	legends := make([]string, len(series))
	named := false
	for i, s := range series {
		data[i] = s.Values
		legends[i] = s.Name
		if s.Name != "" {
			named = true
		}
	}

	opts := []asciigraph.Option{asciigraph.Width(width)}
	if named && capa.Color {
		opts = append(opts, asciigraph.SeriesLegends(legends...))
	}
	if c.Title != "" {
		opts = append(opts, asciigraph.Caption(c.Title))
	}
	return asciigraph.PlotMany(data, opts...)
}
