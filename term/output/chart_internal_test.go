package output

import (
	"bytes"
	"strings"
	"testing"

	"go.ralva.dev/lib/term/chart"
	termformat "go.ralva.dev/lib/term/format"
	termresult "go.ralva.dev/lib/term/result"
)

// artFormatter returns a table formatter whose capability claims an art-capable
// terminal of a known width, so chart drawing is deterministic in tests.
func artFormatter(out *bytes.Buffer) *Formatter {
	f := New(out, FormatTable, "never", true, false)
	capa := termformat.Capability{Art: true, Width: 80}
	f.capability = &capa
	return f
}

func TestChartDrawsOnArtTerminal(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	f := artFormatter(&buf)
	if !f.Chart("Earnings per week", []chart.Series{{Name: "earnings", Values: []float64{1, 4, 2, 8, 5}}}) {
		t.Fatal("Chart returned false on an art-capable table terminal")
	}
	if got := buf.String(); !strings.Contains(got, "Earnings per week") {
		t.Fatalf("Chart output missing title:\n%q", got)
	}
}

func TestChartIsNoOpWithoutArtOrTable(t *testing.T) {
	t.Parallel()

	series := []chart.Series{{Name: "earnings", Values: []float64{1, 2, 3}}}

	noArt := New(&bytes.Buffer{}, FormatTable, "never", true, false)
	capa := termformat.Capability{Art: false, Width: 80}
	noArt.capability = &capa
	if noArt.Chart("t", series) {
		t.Fatal("Chart drew on a non-art terminal")
	}

	json := New(&bytes.Buffer{}, FormatJSON, "never", true, false)
	jsonCapa := termformat.Capability{Art: true, Width: 80}
	json.capability = &jsonCapa
	if json.Chart("t", series) {
		t.Fatal("Chart drew for JSON output")
	}

	empty := artFormatter(&bytes.Buffer{})
	if empty.Chart("t", nil) {
		t.Fatal("Chart drew with no series")
	}
}

func TestChartUnderCaptureAddsPanel(t *testing.T) {
	t.Parallel()

	f := artFormatter(&bytes.Buffer{})
	capture := &termresult.Capture{}
	f.SetCapture(capture)

	if f.Chart("Earnings per week", []chart.Series{{Name: "earnings", Values: []float64{1, 2, 3}}}) {
		t.Fatal("Chart should not write to the writer under a capture")
	}
	panels := capture.Panels()
	if len(panels) != 1 || panels[0].Title() != "Earnings per week" {
		t.Fatalf("captured panels = %v, want one titled panel", panels)
	}
	if panels[0].View(80, 10) == "" {
		t.Fatal("captured chart panel rendered empty")
	}
}

func TestBarsDrawAndCapture(t *testing.T) {
	t.Parallel()

	bars := []chart.Bar{{Label: "a", Value: 3}, {Label: "b", Value: 5}}

	var buf bytes.Buffer
	f := artFormatter(&buf)
	if !f.Bars("Sales", bars) {
		t.Fatal("Bars returned false on an art-capable table terminal")
	}
	if !strings.Contains(buf.String(), "Sales") {
		t.Fatalf("Bars output missing title:\n%q", buf.String())
	}

	captured := artFormatter(&bytes.Buffer{})
	capture := &termresult.Capture{}
	captured.SetCapture(capture)
	if captured.Bars("Sales", bars) {
		t.Fatal("Bars should not write to the writer under a capture")
	}
	if panels := capture.Panels(); len(panels) != 1 || panels[0].Title() != "Sales" {
		t.Fatalf("captured bar panels = %v, want one titled panel", panels)
	}
}

func TestSetThemeAndChartSize(t *testing.T) {
	t.Parallel()

	f := artFormatter(&bytes.Buffer{})

	var custom termformat.Theme
	f.SetTheme(custom)
	if f.capability.Theme != custom {
		t.Fatal("SetTheme did not replace the formatter's palette")
	}

	f.SetChartSize(60, 12)
	if f.chartWidth != 60 || f.chartHeight != 12 {
		t.Fatalf("SetChartSize left width=%d height=%d, want 60/12", f.chartWidth, f.chartHeight)
	}
}
