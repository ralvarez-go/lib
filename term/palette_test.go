package termkit_test

import (
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/ralvarezdev/termkit"
)

func TestDefaultPaletteIsTokyoNight(t *testing.T) {
	t.Parallel()

	if termkit.ColorAccent != termkit.TokyoNight.Accent {
		t.Fatalf("ColorAccent = %v, want TokyoNight.Accent %v", termkit.ColorAccent, termkit.TokyoNight.Accent)
	}
}

//nolint:paralleltest // mutates package-global palette state, so it must not run in parallel
func TestSetPaletteSwitchesColorsAndStyles(t *testing.T) {
	defer termkit.SetPalette(termkit.TokyoNight) // restore the default for other tests

	termkit.SetPalette(termkit.Catppuccin)

	if termkit.ColorAccent != termkit.Catppuccin.Accent {
		t.Fatalf(
			"ColorAccent after SetPalette(Catppuccin) = %v, want %v",
			termkit.ColorAccent,
			termkit.Catppuccin.Accent,
		)
	}
	if termkit.ColorDanger != termkit.Catppuccin.Danger {
		t.Fatalf(
			"ColorDanger after SetPalette(Catppuccin) = %v, want %v",
			termkit.ColorDanger,
			termkit.Catppuccin.Danger,
		)
	}
	if got := termkit.TitleStyle.GetForeground(); got != termkit.Catppuccin.Accent {
		t.Fatalf("TitleStyle foreground after SetPalette(Catppuccin) = %v, want %v", got, termkit.Catppuccin.Accent)
	}
	if got := termkit.ErrorStyle.GetForeground(); got != termkit.Catppuccin.Danger {
		t.Fatalf("ErrorStyle foreground after SetPalette(Catppuccin) = %v, want %v", got, termkit.Catppuccin.Danger)
	}
}

// TestSetPaletteRebuildsMarks pins that the status marks are re-rendered from
// the new styles, not left carrying the previous palette's escape codes.
//
//nolint:paralleltest // mutates package-global palette state, so it must not run in parallel
func TestSetPaletteRebuildsMarks(t *testing.T) {
	defer termkit.SetPalette(termkit.TokyoNight) // restore the default for other tests

	before := termkit.SuccessMark
	termkit.SetPalette(termkit.Catppuccin)

	if termkit.SuccessMark == before {
		t.Fatal("SuccessMark did not change after SetPalette(Catppuccin)")
	}
	if got, want := termkit.SuccessMark, termkit.SuccessStyle.Render("✓"); got != want {
		t.Fatalf("SuccessMark = %q, want SuccessStyle.Render(\"✓\") = %q", got, want)
	}
}

func TestPaletteForAndPalettes(t *testing.T) {
	t.Parallel()

	if p, ok := termkit.PaletteFor("tokyonight"); !ok || p != termkit.TokyoNight {
		t.Fatalf("PaletteFor(tokyonight) = %v, %v", p, ok)
	}
	if _, ok := termkit.PaletteFor("nope"); ok {
		t.Fatal("PaletteFor should reject an unknown name")
	}
	if got := termkit.Palettes(); len(got) != 2 {
		t.Fatalf("Palettes() has %d entries, want 2", len(got))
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
