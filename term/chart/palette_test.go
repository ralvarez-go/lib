package chart

import (
	"testing"

	"github.com/charmbracelet/lipgloss"

	termformat "go.ralva.dev/lib/term/format"
)

func TestSeriesStyleCyclesTheme(t *testing.T) {
	t.Parallel()

	capa := termformat.Capability{Theme: termformat.Catppuccin, Color: true}
	theme := capa.Theme

	want := []lipgloss.AdaptiveColor{
		theme.Accent,
		theme.Brand,
		theme.Info,
		theme.Success,
		theme.Warning,
		theme.Danger,
		theme.Muted,
	}
	for i, color := range want {
		if got := SeriesStyle(i, capa).GetForeground(); got != color {
			t.Fatalf("SeriesStyle(%d).GetForeground() = %v, want %v", i, got, color)
		}
	}
	if got := SeriesStyle(len(want), capa).GetForeground(); got != theme.Accent {
		t.Fatalf("SeriesStyle(%d) did not cycle: got %v, want %v", len(want), got, theme.Accent)
	}
	if got := SeriesStyle(-1, capa).GetForeground(); got != theme.Muted {
		t.Fatalf("SeriesStyle(-1, capa).GetForeground() = %v, want %v", got, theme.Muted)
	}
}

func TestSeriesStyleWithoutColorHasNoForeground(t *testing.T) {
	t.Parallel()

	if got := SeriesStyle(0, termformat.Capability{}).GetForeground(); got != (lipgloss.NoColor{}) {
		t.Fatalf("SeriesStyle(0, termformat.Capability{}).GetForeground() = %v, want NoColor", got)
	}
}

func TestSeriesStylesCount(t *testing.T) {
	t.Parallel()

	if got := len(SeriesStyles(3, termformat.Capability{Color: true})); got != 3 {
		t.Fatalf("len(SeriesStyles(3, termformat.Capability{Color: true})) = %d, want 3", got)
	}
	if got := len(SeriesStyles(0, termformat.Capability{Color: true})); got != 0 {
		t.Fatalf("len(SeriesStyles(0, termformat.Capability{Color: true})) = %d, want 0", got)
	}
}
