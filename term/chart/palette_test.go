package chart

import (
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/ralvarezdev/termkit"
)

func TestSeriesStyleCyclesPalette(t *testing.T) {
	t.Parallel()

	want := []lipgloss.AdaptiveColor{
		termkit.ColorAccent,
		termkit.ColorBrand,
		termkit.ColorInfo,
		termkit.ColorSuccess,
		termkit.ColorWarning,
		termkit.ColorDanger,
		termkit.ColorMuted,
	}
	for i, color := range want {
		if got := SeriesStyle(i, true).GetForeground(); got != color {
			t.Fatalf("SeriesStyle(%d, true).GetForeground() = %v, want %v", i, got, color)
		}
	}
	if got := SeriesStyle(len(want), true).GetForeground(); got != termkit.ColorAccent {
		t.Fatalf("SeriesStyle(%d, true) did not cycle: got %v, want %v", len(want), got, termkit.ColorAccent)
	}
	if got := SeriesStyle(-1, true).GetForeground(); got != termkit.ColorMuted {
		t.Fatalf("SeriesStyle(-1, true).GetForeground() = %v, want %v", got, termkit.ColorMuted)
	}
}

func TestSeriesStyleWithoutColorHasNoForeground(t *testing.T) {
	t.Parallel()

	if got := SeriesStyle(0, false).GetForeground(); got != (lipgloss.NoColor{}) {
		t.Fatalf("SeriesStyle(0, false).GetForeground() = %v, want NoColor", got)
	}
}

func TestSeriesStylesCount(t *testing.T) {
	t.Parallel()

	if got := len(SeriesStyles(3, true)); got != 3 {
		t.Fatalf("len(SeriesStyles(3, true)) = %d, want 3", got)
	}
	if got := len(SeriesStyles(0, true)); got != 0 {
		t.Fatalf("len(SeriesStyles(0, true)) = %d, want 0", got)
	}
}
