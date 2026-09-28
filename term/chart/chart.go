package chart

// Series is one named line in a line chart. Values are plotted in order,
// oldest/leftmost first, with the X axis being each value's position in the
// slice.
type Series struct {
	Name   string
	Values []float64
}

// Chart is a line-chart descriptor: a title and one or more named series. It
// says what to plot, mirroring termkit.Table; Line and Plain decide how, per
// terminal capability.
type Chart struct {
	Title  string
	Series []Series
}

// Bar is one labeled bar in a bar chart. Negative values are drawn as zero,
// matching the underlying renderer.
type Bar struct {
	Label string
	Value float64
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
