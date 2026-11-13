package termkit

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// stubPanel records the size it was last rendered at and returns a marker,
// so tests can assert ResultView paged to it and passed the content size.
type stubPanel struct {
	title        string
	lastW, lastH int
}

func (p *stubPanel) Title() string { return p.title }

func (p *stubPanel) View(width, height int) string {
	p.lastW, p.lastH = width, height
	return "PANEL:" + p.title
}

func TestResultViewPagesTableAndPanel(t *testing.T) {
	t.Parallel()

	panel := &stubPanel{title: "chart"}
	v := NewResultView(Result{
		Breadcrumb: "devtrack › report earnings",
		Tables: []Data{
			{Headers: []string{"PERIOD", "EARNINGS"}, Rows: [][]any{{"2026-07-13", "181.67"}}},
			{Title: "chart", Panel: panel},
		},
	}, 80, 20)

	// Page 1 is the table, with a tab line (2 pages) and the table's header.
	first := v.View()
	if !strings.Contains(first, "Table 1/2") {
		t.Fatalf("expected tab line for two pages:\n%s", first)
	}
	if !strings.Contains(first, "EARNINGS") {
		t.Fatalf("first page should be the table:\n%s", first)
	}

	// Tab moves to the panel, rendered at the current content size.
	v.Update(tea.KeyMsg{Type: tea.KeyTab})
	second := v.View()
	if !strings.Contains(second, "PANEL:chart") {
		t.Fatalf("tab should show the chart panel:\n%s", second)
	}
	if panel.lastW != 80 || panel.lastH <= 0 {
		t.Fatalf("panel rendered at %dx%d, want width 80 and positive height", panel.lastW, panel.lastH)
	}
	if !strings.Contains(second, "chart (2/2)") {
		t.Fatalf("panel page should use its title in the tab line:\n%s", second)
	}

	// Tab wraps back to the table.
	v.Update(tea.KeyMsg{Type: tea.KeyTab})
	if !strings.Contains(v.View(), "EARNINGS") {
		t.Fatalf("tab should wrap back to the table:\n%s", v.View())
	}
}

func TestResultViewPanelOnlyUsesPanelTitle(t *testing.T) {
	t.Parallel()

	panel := &stubPanel{title: "sparkline"}
	v := NewResultView(Result{Breadcrumb: "x", Tables: []Data{{Panel: panel}}}, 60, 12)
	if got := v.View(); !strings.Contains(got, "PANEL:sparkline") {
		t.Fatalf("panel-only result should render the panel:\n%s", got)
	}
}

func TestResultViewPanelHasNoRowActions(t *testing.T) {
	t.Parallel()

	panel := &stubPanel{title: "chart"}
	v := NewResultView(Result{
		Breadcrumb: "x",
		Tables: []Data{
			{Title: "chart", Panel: panel, Actions: []RowAction{{Key: "e", Label: "export"}}},
		},
	}, 60, 12)

	// The panel page must not claim the table's action key.
	if _, handled := v.handleKey("e"); handled {
		t.Fatal("panel page should not handle row actions")
	}
}

func TestCaptureAddPanel(t *testing.T) {
	t.Parallel()

	var c Capture
	c.AddTable(Data{Headers: []string{"A"}})
	c.AddPanel(&stubPanel{title: "chart"})
	c.AddPanel(nil) // ignored

	if got := len(c.Tables()); got != 2 {
		t.Fatalf("Tables() length = %d, want 2 (table + panel)", got)
	}
	if got := len(c.Panels()); got != 1 {
		t.Fatalf("Panels() length = %d, want 1", got)
	}
	// Order is preserved: the panel is the second entry.
	if c.Tables()[1].Panel == nil {
		t.Fatal("panel entry should carry its Panel")
	}
}
