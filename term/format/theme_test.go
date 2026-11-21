package format_test

import (
	"testing"

	"github.com/charmbracelet/lipgloss"

	"go.ralva.dev/lib/term/format"
)

func TestThemeStylesAndMarksFollowTheTheme(t *testing.T) {
	t.Parallel()

	theme := format.Catppuccin
	if got := theme.TitleStyle().GetForeground(); got != theme.Accent {
		t.Fatalf("TitleStyle foreground = %v, want %v", got, theme.Accent)
	}
	if got := theme.ErrorStyle().GetForeground(); got != theme.Danger {
		t.Fatalf("ErrorStyle foreground = %v, want %v", got, theme.Danger)
	}
	if theme.SuccessMark() == format.TokyoNight.SuccessMark() {
		t.Fatal("SuccessMark should differ between themes")
	}
	if got, want := theme.SuccessMark(), theme.SuccessStyle().Render("✓"); got != want {
		t.Fatalf("SuccessMark = %q, want %q", got, want)
	}
}

func TestOrDefaultFillsAZeroTheme(t *testing.T) {
	t.Parallel()

	if got := (format.Theme{}).OrDefault(); got != format.TokyoNight {
		t.Fatalf("zero.OrDefault() = %v, want TokyoNight", got)
	}
	if got := format.Catppuccin.OrDefault(); got != format.Catppuccin {
		t.Fatal("a set theme should be kept")
	}
}

func TestThemeForAndThemes(t *testing.T) {
	t.Parallel()

	if p, ok := format.ThemeFor("tokyonight"); !ok || p != format.TokyoNight {
		t.Fatalf("ThemeFor(tokyonight) = %v, %v", p, ok)
	}
	if _, ok := format.ThemeFor("nope"); ok {
		t.Fatal("ThemeFor should reject an unknown name")
	}
	if got := format.Themes(); len(got) != 2 {
		t.Fatalf("Themes() has %d entries, want 2", len(got))
	}
}

func TestAdaptiveHex(t *testing.T) {
	t.Parallel()

	c := lipgloss.AdaptiveColor{Light: "#111111", Dark: "#222222"}
	if got := format.AdaptiveHex(c, true); got != "#222222" {
		t.Fatalf("AdaptiveHex(dark) = %q, want #222222", got)
	}
	if got := format.AdaptiveHex(c, false); got != "#111111" {
		t.Fatalf("AdaptiveHex(light) = %q, want #111111", got)
	}
}
