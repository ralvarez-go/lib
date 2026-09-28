package termkit_test

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/ralvarezdev/termkit"
)

// TestMain forces a true-color profile so lipgloss.Style.Render emits ANSI
// codes in this non-TTY test process; otherwise lipgloss's own terminal
// auto-detection would silently strip styling regardless of Capability.Color.
func TestMain(m *testing.M) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	os.Exit(m.Run())
}

func TestNewCapabilityColor(t *testing.T) {
	t.Parallel()

	if got := termkit.NewCapability(true).Color; !got {
		t.Fatalf("NewCapability(true).Color = %v, want true", got)
	}
	if got := termkit.NewCapability(false).Color; got {
		t.Fatalf("NewCapability(false).Color = %v, want false", got)
	}
}

func TestCapabilityPaint(t *testing.T) {
	t.Parallel()

	style := lipgloss.NewStyle().Bold(true)

	off := termkit.Capability{Color: false}
	if got := off.Paint("hi", style); got != "hi" {
		t.Fatalf("Paint with Color=false = %q, want unstyled %q", got, "hi")
	}

	on := termkit.Capability{Color: true}
	if got := on.Paint("hi", style); got == "hi" {
		t.Fatalf("Paint with Color=true = %q, want styled output", got)
	}
}

func TestCapabilityAccentAndMuted(t *testing.T) {
	t.Parallel()

	on := termkit.Capability{Color: true}
	if got := on.Accent("x", true); got == "x" {
		t.Fatalf("Accent with Color=true = %q, want styled output", got)
	}
	if got := on.Muted("x"); got == "x" {
		t.Fatalf("Muted with Color=true = %q, want styled output", got)
	}

	off := termkit.Capability{Color: false}
	if got := off.Accent("x", true); got != "x" {
		t.Fatalf("Accent with Color=false = %q, want unstyled %q", got, "x")
	}
	if got := off.Muted("x"); got != "x" {
		t.Fatalf("Muted with Color=false = %q, want unstyled %q", got, "x")
	}
}

func TestCapabilityCenter(t *testing.T) {
	t.Parallel()

	c := termkit.Capability{}
	got := c.Center("ab", 6)
	if lipgloss.Width(got) != 6 {
		t.Fatalf("Center width = %d, want 6", lipgloss.Width(got))
	}
	if !strings.Contains(got, "ab") {
		t.Fatalf("Center(%q) = %q, want it to contain the block", "ab", got)
	}
}
