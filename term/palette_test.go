package termkit

import "testing"

func TestDefaultPaletteIsTokyoNight(t *testing.T) {
	t.Parallel()

	if ColorAccent != TokyoNight.Accent {
		t.Fatalf("ColorAccent = %v, want TokyoNight.Accent %v", ColorAccent, TokyoNight.Accent)
	}
}

//nolint:paralleltest // mutates package-global palette state, so it must not run in parallel
func TestSetPaletteSwitchesColorsAndStyles(t *testing.T) {
	defer SetPalette(TokyoNight) // restore the default for other tests

	SetPalette(Catppuccin)

	if ColorAccent != Catppuccin.Accent {
		t.Fatalf("ColorAccent after SetPalette(Catppuccin) = %v, want %v", ColorAccent, Catppuccin.Accent)
	}
	if ColorDanger != Catppuccin.Danger {
		t.Fatalf("ColorDanger after SetPalette(Catppuccin) = %v, want %v", ColorDanger, Catppuccin.Danger)
	}
	if got := TitleStyle.GetForeground(); got != Catppuccin.Accent {
		t.Fatalf("TitleStyle foreground after SetPalette(Catppuccin) = %v, want %v", got, Catppuccin.Accent)
	}
	if got := ErrorStyle.GetForeground(); got != Catppuccin.Danger {
		t.Fatalf("ErrorStyle foreground after SetPalette(Catppuccin) = %v, want %v", got, Catppuccin.Danger)
	}
}

// TestSetPaletteRebuildsMarks pins that the status marks are re-rendered from
// the new styles, not left carrying the previous palette's escape codes.
//
//nolint:paralleltest // mutates package-global palette state, so it must not run in parallel
func TestSetPaletteRebuildsMarks(t *testing.T) {
	defer SetPalette(TokyoNight) // restore the default for other tests

	before := SuccessMark
	SetPalette(Catppuccin)

	if SuccessMark == before {
		t.Fatal("SuccessMark did not change after SetPalette(Catppuccin)")
	}
	if got, want := SuccessMark, SuccessStyle.Render("✓"); got != want {
		t.Fatalf("SuccessMark = %q, want SuccessStyle.Render(\"✓\") = %q", got, want)
	}
}
