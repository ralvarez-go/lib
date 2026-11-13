package termkit

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestSelectAlignString(t *testing.T) {
	t.Parallel()
	cases := map[SelectAlign]string{
		SelectAlignLeft:   "left",
		SelectAlignCenter: "center",
		SelectAlignRight:  "right",
	}
	for align, want := range cases {
		if got := align.String(); got != want {
			t.Errorf("SelectAlign(%d).String() = %q, want %q", align, got, want)
		}
	}
}

// An unset config gives the zero value, and the zero value must be Left, so
// every field lines up without anyone opting in.
func TestSelectAlignZeroValueIsLeft(t *testing.T) {
	t.Parallel()
	var zero SelectAlign
	if zero != SelectAlignLeft {
		t.Errorf("zero value = %v, want SelectAlignLeft", zero)
	}
	if got := zero.String(); got != "left" {
		t.Errorf("zero value String() = %q, want \"left\"", got)
	}
}

// A config file or flag parser can hand us a value outside the enum; that must
// not panic and must still line up.
func TestSelectAlignPosition_outOfRangeFallsBackToLeft(t *testing.T) {
	t.Parallel()
	if got := SelectAlign(99).Position(); got != lipgloss.Left {
		t.Errorf("SelectAlign(99).Position() = %v, want Left", got)
	}
	if got := SelectAlign(-1).Position(); got != lipgloss.Left {
		t.Errorf("SelectAlign(-1).Position() = %v, want Left", got)
	}
}

func TestSelectAlignPosition(t *testing.T) {
	t.Parallel()
	cases := map[SelectAlign]lipgloss.Position{
		SelectAlignLeft:   lipgloss.Left,
		SelectAlignCenter: lipgloss.Center,
		SelectAlignRight:  lipgloss.Right,
	}
	for align, want := range cases {
		if got := align.Position(); got != want {
			t.Errorf("SelectAlign(%v).Position() = %v, want %v", align, got, want)
		}
	}
}

func TestSelectAligns(t *testing.T) {
	t.Parallel()
	got := SelectAligns()
	if len(got) != 3 || got[0] != SelectAlignLeft || got[1] != SelectAlignCenter || got[2] != SelectAlignRight {
		t.Errorf("SelectAligns() = %v, want left, center, right", got)
	}
}

// The misalignment this exists to fix: huh centers the toggle inside a box as
// wide as max(buttons, title), so a longer question moves it right. Pinning
// every toggle to Left must make two questions of different lengths start their
// toggle at the same column — and Center must not.
func TestSelectAlign_ColumnIsStableAcrossQuestionLengths(t *testing.T) {
	t.Parallel()

	const buttons = "Yes No"

	// toggleOffset renders the toggle the way huh does — buttons inside a box as
	// wide as the title — and reports how far into that box the buttons start.
	toggleOffset := func(title string, align SelectAlign) int {
		row := lipgloss.NewStyle().
			Width(lipgloss.Width(title)).
			Align(align.Position()).
			Render(buttons)

		return len(row) - len(strings.TrimLeft(row, " "))
	}

	titles := []string{
		"Delete it?",
		"Delete every installed skill and its manifest entry?",
	}

	for _, title := range titles {
		if got := toggleOffset(title, SelectAlignLeft); got != 0 {
			t.Errorf("Left: title %q indents the toggle by %d, want 0", title, got)
		}
	}

	// Center is the bug: identical buttons, different indent, so two questions
	// on one screen show their toggles in different columns.
	short, long := toggleOffset(titles[0], SelectAlignCenter), toggleOffset(titles[1], SelectAlignCenter)
	if short == long {
		t.Errorf("Center: both titles indent the toggle by %d, expected them to differ", short)
	}
}
