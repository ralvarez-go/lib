package markdown

import (
	"strings"
	"testing"

	termformat "go.ralva.dev/lib/term/format"
)

func TestRenderEmptyPassesThrough(t *testing.T) {
	t.Parallel()

	if got := Render("", 40, termformat.TokyoNight); got != "" {
		t.Fatalf("Render(\"\") = %q, want empty", got)
	}
	if got := Render("  \n\t", 40, termformat.TokyoNight); got != "  \n\t" {
		t.Fatalf("whitespace-only input should pass through, got %q", got)
	}
}

func TestRenderKeepsTextAndStripsHeadingMarkers(t *testing.T) {
	t.Parallel()

	out := Render("## keys\n\n| key | action |\n| --- | --- |\n| `ctrl+f` | filter |\n", 60, termformat.TokyoNight)
	if !strings.Contains(out, "keys") {
		t.Fatalf("rendered output should contain the heading text:\n%s", out)
	}
	if !strings.Contains(out, "ctrl+f") {
		t.Fatalf("rendered output should contain the table cell:\n%s", out)
	}
	if strings.Contains(out, "## keys") {
		t.Fatalf("the literal heading marker should not survive rendering:\n%s", out)
	}
}

func TestRenderClampsWidth(t *testing.T) {
	t.Parallel()

	// A non-positive width must not panic or drop content.
	out := Render("hello", 0, termformat.TokyoNight)
	if !strings.Contains(out, "hello") {
		t.Fatalf("rendered output should contain the text:\n%s", out)
	}
}

func TestRenderTrimsBlankEdges(t *testing.T) {
	t.Parallel()

	out := Render("hello", 40, termformat.TokyoNight)
	if strings.HasPrefix(out, "\n") || strings.HasSuffix(out, "\n") {
		t.Fatalf("rendered output should not start or end with a blank line: %q", out)
	}
}
