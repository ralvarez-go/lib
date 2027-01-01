package chart

import (
	"strings"
	"testing"

	termformat "go.ralva.dev/lib/term/format"
)

// art is a Capability for an art-capable terminal of a fixed width; color is
// the only thing a renderer branches on when art is available.
func art(color bool) termformat.Capability {
	return termformat.Capability{Color: color, Art: true, Width: 80}
}

func TestLineRendersTitleAndData(t *testing.T) {
	t.Parallel()

	c := Chart{Title: "balance", Series: []Series{{Name: "checking", Values: []float64{1, 4, 2, 8, 5}}}}
	out := c.Line(40, 12, art(false))
	if strings.TrimSpace(out) == "" {
		t.Fatal("Line returned empty for valid input")
	}
	if !strings.Contains(out, "balance") {
		t.Fatalf("Line output missing title:\n%q", out)
	}
}

func TestLineHandlesConstantAndMultipleSeries(t *testing.T) {
	t.Parallel()

	c := Chart{Series: []Series{
		{Name: "a", Values: []float64{3, 3, 3, 3}},
		{Name: "b", Values: []float64{3, 3, 3, 3}},
	}}
	if out := c.Line(30, 8, art(false)); out == "" {
		t.Fatal("Line returned empty for constant-valued series")
	}
}

func TestLineGuards(t *testing.T) {
	t.Parallel()

	c := Chart{Series: []Series{{Values: []float64{1, 2}}}}
	if out := c.Line(30, 8, termformat.Capability{Art: false}); out != "" {
		t.Fatalf("Line with Art=false = %q, want empty", out)
	}
	if out := c.Line(30, 8, art(false)); out == "" {
		t.Fatal("Line with Art=true returned empty")
	}
	if out := (Chart{}).Line(30, 8, art(false)); out != "" {
		t.Fatalf("Line with no data = %q, want empty", out)
	}
	if out := c.Line(1, 8, art(false)); out != "" {
		t.Fatalf("Line with too-small width = %q, want empty", out)
	}
}

func TestPlainRendersWithoutArt(t *testing.T) {
	t.Parallel()

	c := Chart{Title: "revenue", Series: []Series{{Name: "a", Values: []float64{0, 1, 2, 3, 4}}}}
	out := c.Plain(40, termformat.Capability{Art: false})
	if strings.TrimSpace(out) == "" {
		t.Fatal("Plain returned empty for valid input")
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("Plain with color off emitted an ANSI escape:\n%q", out)
	}
	if got := (Chart{}).Plain(40, termformat.Capability{Art: false}); got != "" {
		t.Fatalf("Plain with no data = %q, want empty", got)
	}
}

func TestBarsRenders(t *testing.T) {
	t.Parallel()

	bars := []Bar{{Label: "Jan", Value: 10}, {Label: "Feb", Value: 20}}
	if out := Bars(bars, 40, 10, art(false)); strings.TrimSpace(out) == "" {
		t.Fatal("Bars returned empty for valid input")
	}
	if out := Bars(nil, 40, 10, art(false)); out != "" {
		t.Fatalf("Bars with no bars = %q, want empty", out)
	}
}

func TestSparklineRenders(t *testing.T) {
	t.Parallel()

	if out := Sparkline([]float64{0, 1, 2, 1, 0, 3}, 20, art(false)); strings.TrimSpace(out) == "" {
		t.Fatal("Sparkline returned empty for valid input")
	}
	if out := Sparkline(nil, 20, art(false)); out != "" {
		t.Fatalf("Sparkline with no values = %q, want empty", out)
	}
}

func TestBarChartRendersWithTitle(t *testing.T) {
	t.Parallel()

	chart := BarChart{Title: "Spend", Bars: []Bar{{Label: "a", Value: 3}, {Label: "b", Value: 5}}}
	out := chart.Render(40, 10, art(false))
	if !strings.HasPrefix(out, "Spend\n") {
		t.Fatalf("Render should lead with the title row, got %q", out)
	}
	if got := Bars(chart.Bars, 40, 10, art(false)); strings.Contains(got, "Spend") || got == "" {
		t.Fatal("Bars should render the same chart without a title")
	}
	if out := (BarChart{Title: "x"}).Render(40, 10, art(false)); out != "" {
		t.Fatalf("no bars = %q, want empty", out)
	}
}

func TestSparkRenders(t *testing.T) {
	t.Parallel()

	spark := Spark{Values: []float64{0, 1, 2, 1, 0, 3}}
	out := spark.Render(20, art(false))
	if strings.TrimSpace(out) == "" {
		t.Fatal("Render returned empty for valid input")
	}
	if out != Sparkline(spark.Values, 20, art(false)) {
		t.Fatal("Sparkline should match Spark.Render")
	}
	if got := spark.Render(20, termformat.Capability{}); got != "" {
		t.Fatalf("no art = %q, want empty", got)
	}
}

func TestFitString(t *testing.T) {
	t.Parallel()

	cases := []struct {
		fit  Fit
		want string
	}{
		{FitStretch, "stretch"},
		{FitNatural, "natural"},
		{Fit(99), "unknown"},
	}
	for _, c := range cases {
		if got := c.fit.String(); got != c.want {
			t.Errorf("Fit(%d).String() = %q, want %q", c.fit, got, c.want)
		}
	}
}
