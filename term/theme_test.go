package term_test

import (
	"testing"

	"github.com/charmbracelet/lipgloss"

	"go.ralva.dev/lib/term"
)

func TestThemeStylesAndMarksFollowTheTheme(t *testing.T) {
	t.Parallel()

	theme := term.Catppuccin
	if got := theme.TitleStyle().GetForeground(); got != theme.Accent {
		t.Fatalf("TitleStyle foreground = %v, want %v", got, theme.Accent)
	}
	if got := theme.ErrorStyle().GetForeground(); got != theme.Danger {
		t.Fatalf("ErrorStyle foreground = %v, want %v", got, theme.Danger)
	}
	if theme.SuccessMark() == term.TokyoNight.SuccessMark() {
		t.Fatal("SuccessMark should differ between themes")
	}
	if got, want := theme.SuccessMark(), theme.SuccessStyle().Render("✓"); got != want {
		t.Fatalf("SuccessMark = %q, want %q", got, want)
	}
}

func TestOrDefaultFillsAZeroTheme(t *testing.T) {
	t.Parallel()

	if got := (term.Theme{}).OrDefault(); got != term.TokyoNight {
		t.Fatalf("zero.OrDefault() = %v, want TokyoNight", got)
	}
	if got := term.Catppuccin.OrDefault(); got != term.Catppuccin {
		t.Fatal("a set theme should be kept")
	}
}

func TestThemeForAndThemes(t *testing.T) {
	t.Parallel()

	if p, ok := term.ThemeFor("tokyonight"); !ok || p != term.TokyoNight {
		t.Fatalf("ThemeFor(tokyonight) = %v, %v", p, ok)
	}
	if _, ok := term.ThemeFor("nope"); ok {
		t.Fatal("ThemeFor should reject an unknown name")
	}
	if got := term.Themes(); len(got) != 2 {
		t.Fatalf("Themes() has %d entries, want 2", len(got))
	}
}

func TestAdaptiveHex(t *testing.T) {
	t.Parallel()

	c := lipgloss.AdaptiveColor{Light: "#111111", Dark: "#222222"}
	if got := term.AdaptiveHex(c, true); got != "#222222" {
		t.Fatalf("AdaptiveHex(dark) = %q, want #222222", got)
	}
	if got := term.AdaptiveHex(c, false); got != "#111111" {
		t.Fatalf("AdaptiveHex(light) = %q, want #111111", got)
	}
}
