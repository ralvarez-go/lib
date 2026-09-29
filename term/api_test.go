// Package termkit_test exercises termkit's exported surface as an external
// consumer would; the internal tests in package termkit still cover state that
// is deliberately unexported (ResultView paging internals).
package termkit_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/ralvarezdev/termkit"
)

func TestDefaultPaletteIsTokyoNightExternal(t *testing.T) {
	t.Parallel()

	if termkit.ColorAccent != termkit.TokyoNight.Accent {
		t.Fatalf("ColorAccent = %v, want TokyoNight.Accent", termkit.ColorAccent)
	}
	if got := termkit.TitleStyle.GetForeground(); got != termkit.ColorAccent {
		t.Fatalf("TitleStyle foreground = %v, want ColorAccent", got)
	}
}

func TestWriteTableAndSortRowsExternal(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	termkit.WriteTable(&buf, []string{"Name", "Status"}, [][]any{{"beta", "failed"}, {"alpha", "ok"}}, false, nil)
	if out := buf.String(); !strings.Contains(out, "NAME") || !strings.Contains(out, "alpha") {
		t.Fatalf("WriteTable output missing header/cell:\n%s", out)
	}

	rows := [][]any{{"33"}, {"2"}, {"10"}}
	got := termkit.SortRows([]string{"Count"}, rows, &termkit.Sort{Column: "Count"})
	if got[0][0] != "2" || got[2][0] != "33" {
		t.Fatalf("SortRows(numeric) = %v, want 2,10,33 order", got)
	}
}

func TestCaptureExternal(t *testing.T) {
	t.Parallel()

	var c termkit.Capture
	c.AddTable(termkit.Data{Headers: []string{"ID"}})
	c.AddMessage("hello")

	if got := c.Tables(); len(got) != 1 {
		t.Fatalf("Tables() = %v, want one table", got)
	}
	if got := c.Messages(); len(got) != 1 || got[0] != "hello" {
		t.Fatalf("Messages() = %v, want [hello]", got)
	}
}

func TestBannerExternal(t *testing.T) {
	t.Parallel()

	c := termkit.Capability{Color: false, Art: true}
	spec := termkit.BannerSpec{
		Wordmark:         "AB",
		WordmarkGradient: nil, // must not panic (empty-gradient guard)
		BrandGlyph:       "*",
		Tagline:          "tag",
		CompactHeadline:  "compact",
		MinArtWidth:      10,
		MinArtHeight:     1,
		WordmarkWidth:    2,
	}

	if got := c.Banner(spec); !strings.Contains(got, "tag") {
		t.Fatalf("Banner = %q, want the tagline", got)
	}
}

func TestResultViewExternal(t *testing.T) {
	t.Parallel()

	v := termkit.NewResultView(termkit.Result{
		Breadcrumb: "app report",
		Messages:   []string{"total: 8h"},
		Tables:     []termkit.Data{{Headers: []string{"Day"}, Rows: [][]any{{"Mon"}}}},
	}, 80, 20)

	view := v.View()
	for _, want := range []string{"app report", "total: 8h", "Mon"} {
		if !strings.Contains(view, want) {
			t.Fatalf("result view missing %q:\n%s", want, view)
		}
	}

	v.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !v.Closed() {
		t.Fatal("esc should close the result view")
	}
}

func TestViewHelpersExternal(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{Use: "list"}
	if termkit.IsTableView(cmd) {
		t.Fatal("unmarked command should not be a table view")
	}
	termkit.MarkTableView(cmd)
	if !termkit.IsTableView(cmd) {
		t.Fatal("marked command should be a table view")
	}

	capture := &termkit.Capture{}
	ctx := termkit.WithCapture(context.Background(), capture)
	if termkit.CaptureFromContext(ctx) != capture {
		t.Fatal("CaptureFromContext did not round-trip the capture")
	}
}

func TestTextHelpersExternal(t *testing.T) {
	t.Parallel()

	if got := termkit.PadRight("ab", 4); got != "ab  " {
		t.Fatalf("PadRight(ab,4) = %q, want %q", got, "ab  ")
	}
	if got := termkit.Width("\x1b[1mabc\x1b[0m"); got != 3 {
		t.Fatalf("Width(styled) = %d, want 3", got)
	}
}

// TestStatusAndHelpersExternal pins that the status vocabulary and the
// text/key helpers are reachable from outside the package.
func TestStatusAndHelpersExternal(t *testing.T) {
	t.Parallel()

	if c, ok := termkit.StatusColor("APPROVED"); !ok || c != termkit.ColorSuccess {
		t.Fatalf("StatusColor(APPROVED) = %v, %v; want the success color", c, ok)
	}
	if termkit.StatusDanger.String() != "danger" {
		t.Fatalf("StatusDanger.String() = %q, want danger", termkit.StatusDanger.String())
	}
	if got := termkit.StripANSI("\x1b[31mred\x1b[0m"); got != "red" {
		t.Fatalf("StripANSI = %q, want red", got)
	}
	if got := termkit.BindingKeys(termkit.DefaultKeyMap().Toggle); got != "space" {
		t.Fatalf("BindingKeys(Toggle) = %q, want space", got)
	}
	if got := termkit.Label(termkit.DefaultKeyMap().ListUp); got != "up" {
		t.Fatalf("Label(ListUp) = %q, want up", got)
	}
}
