package termkit_test

import (
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/ralvarezdev/termkit"
)

func TestThemeStylesAndMarksFollowTheTheme(t *testing.T) {
	t.Parallel()

	theme := termkit.Catppuccin
	if got := theme.TitleStyle().GetForeground(); got != theme.Accent {
		t.Fatalf("TitleStyle foreground = %v, want %v", got, theme.Accent)
	}
	if got := theme.ErrorStyle().GetForeground(); got != theme.Danger {
		t.Fatalf("ErrorStyle foreground = %v, want %v", got, theme.Danger)
	}
	if theme.SuccessMark() == termkit.TokyoNight.SuccessMark() {
		t.Fatal("SuccessMark should differ between themes")
	}
	if got, want := theme.SuccessMark(), theme.SuccessStyle().Render("✓"); got != want {
		t.Fatalf("SuccessMark = %q, want %q", got, want)
	}
}

func TestOrDefaultFillsAZeroTheme(t *testing.T) {
	t.Parallel()

	if got := (termkit.Theme{}).OrDefault(); got != termkit.TokyoNight {
		t.Fatalf("zero.OrDefault() = %v, want TokyoNight", got)
	}
	if got := termkit.Catppuccin.OrDefault(); got != termkit.Catppuccin {
		t.Fatal("a set theme should be kept")
	}
}

func TestThemeForAndThemes(t *testing.T) {
	t.Parallel()

	if p, ok := termkit.ThemeFor("tokyonight"); !ok || p != termkit.TokyoNight {
		t.Fatalf("ThemeFor(tokyonight) = %v, %v", p, ok)
	}
	if _, ok := termkit.ThemeFor("nope"); ok {
		t.Fatal("ThemeFor should reject an unknown name")
	}
	if got := termkit.Themes(); len(got) != 2 {
		t.Fatalf("Themes() has %d entries, want 2", len(got))
	}
}

func TestAdaptiveHex(t *testing.T) {
	t.Parallel()

	c := lipgloss.AdaptiveColor{Light: "#111111", Dark: "#222222"}
	if got := termkit.AdaptiveHex(c, true); got != "#222222" {
		t.Fatalf("AdaptiveHex(dark) = %q, want #222222", got)
	}
	if got := termkit.AdaptiveHex(c, false); got != "#111111" {
		t.Fatalf("AdaptiveHex(light) = %q, want #111111", got)
	}
}
