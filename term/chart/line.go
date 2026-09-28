package chart

import (
	"fmt"
	"math"

	"github.com/NimbleMarkets/ntcharts/canvas/runes"
	"github.com/NimbleMarkets/ntcharts/linechart/streamlinechart"

	"github.com/ralvarezdev/termkit"
)

const (
	// minChartDim is the smallest width or height a chart is rendered at;
	// below this the ASCII canvas has no room and every renderer returns "".
	minChartDim = 2

	// yRangePadding widens the computed Y range by this fraction of the data's
	// span, so the extremes don't sit flush against the top/bottom axis.
	yRangePadding = 0.05
)

// Line renders c as a multi-series line chart width columns wide and height
// rows tall, using ntcharts and the active palette. A non-empty title takes
// the first row. It returns "" when there is no data, when the size is too
// small, or when cap.Art is false — use Plain for a color-free, non-art
// fallback.
func (c Chart) Line(width, height int, capa termkit.Capability) string {
	series := nonEmptySeries(c.Series)
	if len(series) == 0 || width < minChartDim || height < minChartDim || !capa.Art {
		return ""
	}

	chartHeight := height
	title := ""
	if c.Title != "" && chartHeight > minChartDim {
		title = TitleStyle(capa.Color).Render(c.Title) + "\n"
		chartHeight--
	}

	lo, hi := valueRange(series)
	styles := SeriesStyles(len(series), capa.Color)
	opts := []streamlinechart.Option{
		streamlinechart.WithYRange(lo, hi),
		streamlinechart.WithAxesStyles(AxisStyle(capa.Color), LabelStyle(capa.Color)),
	}
	for i := range series {
		opts = append(opts, streamlinechart.WithDataSetStyles(dataSetName(i), runes.ArcLineStyle, styles[i]))
	}

	m := streamlinechart.New(width, chartHeight, opts...)
	for i, s := range series {
		for _, v := range s.Values {
			m.PushDataSet(dataSetName(i), v)
		}
	}
	m.DrawAll()
	return title + m.View()
}

// valueRange returns a Y range that encloses every value across series, padded
// so the extremes aren't flush against the axis. A zero-width range (all
// values equal) is widened so the renderer never divides by zero.
func valueRange(series []Series) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, s := range series {
		for _, v := range s.Values {
			lo = math.Min(lo, v)
			hi = math.Max(hi, v)
		}
	}
	switch {
	case math.IsInf(lo, 1) || math.IsInf(hi, -1):
		return 0, 1
	case lo == hi:
		return lo - 1, hi + 1
	default:
		pad := (hi - lo) * yRangePadding
		return lo - pad, hi + pad
	}
}

// dataSetName is an index-based dataset key, stable regardless of Series.Name
// (names are neither unique nor shown by the renderer).
func dataSetName(i int) string {
	return fmt.Sprintf("series-%d", i)
}
