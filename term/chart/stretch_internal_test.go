package chart

import (
	"slices"
	"strings"
	"testing"
)

func TestResampleInterpolatesAndKeepsEnds(t *testing.T) {
	t.Parallel()

	got := resample([]float64{0, 10}, 5)
	want := []float64{0, 2.5, 5, 7.5, 10}
	if !slices.Equal(got, want) {
		t.Fatalf("resample = %v, want %v", got, want)
	}

	same := []float64{1, 2, 3}
	if got := resample(same, 3); !slices.Equal(got, same) {
		t.Errorf("resample to the same size = %v, want %v", got, same)
	}
}

func TestFitSeriesFillsWidthAndKeepsSeriesAligned(t *testing.T) {
	t.Parallel()

	long := Series{Name: "long", Values: []float64{1, 2, 3, 4, 5}}
	short := Series{Name: "short", Values: []float64{1, 2, 3}}

	got := fitSeries([]Series{long, short}, 41)
	if n := len(got[0].Values); n != 41 {
		t.Errorf("longest series has %d points, want 41", n)
	}
	// The short series covers 2 of the long one's 4 intervals, so half the width.
	if n := len(got[1].Values); n != 21 {
		t.Errorf("short series has %d points, want 21", n)
	}
	if got[0].Values[0] != 1 || got[0].Values[40] != 5 {
		t.Errorf("ends moved: %v..%v", got[0].Values[0], got[0].Values[40])
	}
}

func TestFitSeriesDownsamplesLongSeries(t *testing.T) {
	t.Parallel()

	values := make([]float64, 100)
	for i := range values {
		values[i] = float64(i)
	}

	got := fitSeries([]Series{{Values: values}}, 41)
	if n := len(got[0].Values); n != 41 {
		t.Fatalf("downsampled series has %d points, want 41", n)
	}
	if got[0].Values[0] != 0 || got[0].Values[40] != 99 {
		t.Errorf("downsample must keep both ends, got %v..%v", got[0].Values[0], got[0].Values[40])
	}
	// A middle point is sampled from the original span, not just the newest
	// values (which is what the renderer would otherwise keep).
	if got[0].Values[20] < 40 || got[0].Values[20] > 60 {
		t.Errorf("middle sample = %v, want a value near the middle of 0..99", got[0].Values[20])
	}
}

func TestFitSeriesLeavesMatchingOrTinySeriesAlone(t *testing.T) {
	t.Parallel()

	wide := []Series{{Values: []float64{1, 2, 3, 4}}}
	if got := fitSeries(wide, 4); len(got[0].Values) != 4 {
		t.Errorf("a series as wide as the plot changed: %v", got[0].Values)
	}

	single := []Series{{Values: []float64{7}}}
	if got := fitSeries(single, 40); len(got[0].Values) != 1 {
		t.Errorf("a single point changed: %v", got[0].Values)
	}
}

// leftmostDrawn is the leftmost column holding a drawn rune right of the Y
// axis, ignoring the bottom axis rows: the chart plots newest-rightmost, so a
// short series that is not stretched leaves the left of the plot empty.
func leftmostDrawn(out string) int {
	const (
		axisCols = 2 // the Y label and the axis line
		axisRows = 2 // the X axis and its labels
	)
	lines := strings.Split(out, "\n")
	leftmost := -1
	for _, line := range lines[:len(lines)-axisRows] {
		runes := []rune(line)
		for col := axisCols; col < len(runes); col++ {
			if runes[col] != ' ' && (leftmost < 0 || col < leftmost) {
				leftmost = col
			}
		}
	}

	return leftmost
}

func TestLineFitStretchesOnlyByDefault(t *testing.T) {
	t.Parallel()

	series := []Series{{Name: "s", Values: []float64{1, 4, 2, 8, 5}}}
	const width = 80

	stretched := Chart{Series: series}.Line(width, 10, art(false))
	natural := Chart{Series: series, Fit: FitNatural}.Line(width, 10, art(false))

	if got := leftmostDrawn(stretched); got < 0 || got > width/4 {
		t.Errorf("stretched chart starts at column %d of %d, want it to start near the axis", got, width)
	}
	if got := leftmostDrawn(natural); got < width/2 {
		t.Errorf("natural chart starts at column %d of %d, want a short series to stay on the right", got, width)
	}
}
