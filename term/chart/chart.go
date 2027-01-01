package chart

// Fit is how a line chart lays out a series that has fewer points than the
// plot has columns.
type Fit int

type (
	// Series is one named line in a line chart. Values are plotted in order,
	// oldest/leftmost first, with the X axis being each value's position in the
	// slice.
	Series struct {
		Name   string
		Values []float64
	}

	// Chart is a line-chart descriptor: a title and one or more named series. It
	// says what to plot, mirroring termformat.Table; Line and Plain decide how, per
	// terminal capability.
	Chart struct {
		Title  string
		Series []Series
		// Fit says how a series shorter than the plot is laid out; the zero
		// value stretches it across the full width.
		Fit Fit
	}

	// Bar is one labeled bar in a bar chart. Negative values are drawn as zero,
	// matching the underlying renderer.
	Bar struct {
		Label string
		Value float64
	}
)

const (
	// FitStretch resamples the series to span the full plot width (the
	// default): a short series is stretched so it does not fill only a sliver,
	// and a series longer than the plot is downsampled so its whole history
	// shows instead of only the newest columns.
	FitStretch Fit = iota
	// FitNatural plots one point per column, leaving the rest of the width
	// empty (and showing only the newest points when the series is longer than
	// the plot); use it when the X axis is a real scale, not just an ordering.
	FitNatural
)

// String returns the stable name of f, or "unknown" for an unrecognized value.
func (f Fit) String() string {
	switch f {
	case FitStretch:
		return "stretch"
	case FitNatural:
		return "natural"
	default:
		return "unknown"
	}
}

// nonEmptySeries returns the series that actually carry values, preserving
// order, so a renderer never has to special-case an empty one.
func nonEmptySeries(series []Series) []Series {
	out := make([]Series, 0, len(series))
	for _, s := range series {
		if len(s.Values) > 0 {
			out = append(out, s)
		}
	}
	return out
}
