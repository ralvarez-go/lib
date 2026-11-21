package chart

import (
	"fmt"
	"math"

	"github.com/NimbleMarkets/ntcharts/canvas/runes"
	"github.com/NimbleMarkets/ntcharts/linechart/streamlinechart"

	termformat "go.ralva.dev/lib/term/format"
)

const (
	// minChartDim is the smallest width or height a chart is rendered at;
	// below this the ASCII canvas has no room and every renderer returns "".
	minChartDim = 2

	// yRangePadding widens the computed Y range by this fraction of the data's
	// span, so the extremes don't sit flush against the top/bottom axis.
	yRangePadding = 0.05

	// minStretchPoints is the fewest points a series needs to be resampled:
	// interpolation needs two ends.
	minStretchPoints = 2
)

// Line renders c as a multi-series line chart width columns wide and height
// rows tall, using ntcharts and the active palette. A non-empty title takes
// the first row. It returns "" when there is no data, when the size is too
// small, or when cap.Art is false — use Plain for a color-free, non-art
// fallback.
func (c Chart) Line(width, height int, capa termformat.Capability) string {
	series := nonEmptySeries(c.Series)
	if len(series) == 0 || width < minChartDim || height < minChartDim || !capa.Art {
		return ""
	}

	chartHeight := height
	title := ""
	if c.Title != "" && chartHeight > minChartDim {
		title = TitleStyle(capa).Render(c.Title) + "\n"
		chartHeight--
	}

	lo, hi := valueRange(series)
	styles := SeriesStyles(len(series), capa)
	opts := []streamlinechart.Option{
		streamlinechart.WithYRange(lo, hi),
		streamlinechart.WithAxesStyles(AxisStyle(capa), LabelStyle(capa)),
	}
	for i := range series {
		opts = append(opts, streamlinechart.WithDataSetStyles(dataSetName(i), runes.ArcLineStyle, styles[i]))
	}

	m := streamlinechart.New(width, chartHeight, opts...)
	if c.Fit == FitStretch {
		series = fitSeries(series, m.GraphWidth())
	}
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

// fitSeries resamples series to span graphWidth columns by linear
// interpolation, in either direction: a series shorter than the plot is
// stretched to fill the width (the chart plots one value per column, so a
// short series would otherwise fill only a sliver), and a series longer than
// the plot is downsampled so its whole history shows instead of the renderer
// keeping only the newest columns. One factor applies to every series, so
// their points stay aligned; a series that already matches the plot width, a
// single-point series, or a plot too narrow to fit into is left as is.
func fitSeries(series []Series, graphWidth int) []Series {
	longest := 0
	for _, s := range series {
		longest = max(longest, len(s.Values))
	}
	if longest < minStretchPoints || graphWidth < minChartDim {
		return series
	}

	out := make([]Series, len(series))
	for i, s := range series {
		out[i] = s
		if len(s.Values) < minStretchPoints {
			continue
		}
		n := (len(s.Values)-1)*(graphWidth-1)/(longest-1) + 1
		// A series much shorter than the longest can round down to one column
		// when the plot is narrower than the data; keep at least its two ends.
		n = max(n, minStretchPoints)
		if n != len(s.Values) {
			out[i].Values = resample(s.Values, n)
		}
	}

	return out
}

// resample returns n points spread evenly over values, interpolating linearly
// between neighbors; the first and last points are kept exactly. n may be
// larger (upsample) or smaller (downsample) than len(values); a series already
// n points long, or too short to interpolate, is returned unchanged.
func resample(values []float64, n int) []float64 {
	if n == len(values) || n < 1 || len(values) < minStretchPoints {
		return values
	}

	out := make([]float64, n)
	step := float64(len(values)-1) / float64(n-1)
	for i := range out {
		pos := float64(i) * step
		lo := int(pos)
		if lo >= len(values)-1 {
			out[i] = values[len(values)-1]
			continue
		}
		frac := pos - float64(lo)
		out[i] = values[lo] + (values[lo+1]-values[lo])*frac
	}

	return out
}
