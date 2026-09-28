package termkit

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestResultViewRendersTable(t *testing.T) {
	t.Parallel()

	table := Data{
		Headers: []string{"ID", "NAME"},
		Rows:    [][]any{{1, "alpha"}, {2, "beta"}},
	}
	v := NewResultView(Result{
		Breadcrumb: "devtrack › me",
		Messages:   []string{"Week total: 8h"},
		Tables:     []Data{table},
	}, 80, 20)

	view := v.View()
	if !strings.Contains(view, "devtrack › me") {
		t.Fatalf("view missing breadcrumb:\n%s", view)
	}
	if !strings.Contains(view, "Week total: 8h") {
		t.Fatalf("view missing message:\n%s", view)
	}
	if !strings.Contains(view, "NAME") || !strings.Contains(view, "alpha") {
		t.Fatalf("view missing header/cell:\n%s", view)
	}
	if strings.Contains(view, "Table 1/1") {
		t.Fatalf("single table should not show a tab line:\n%s", view)
	}
}

func TestResultViewEscCloses(t *testing.T) {
	t.Parallel()

	table := Data{Headers: []string{"Day"}, Rows: [][]any{{"Mon"}}}
	v := NewResultView(Result{Breadcrumb: "devtrack › week", Tables: []Data{table}}, 80, 20)

	v.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !v.Closed() {
		t.Fatal("esc should close the result view")
	}
}

func TestResultViewMessagesOnly(t *testing.T) {
	t.Parallel()

	v := NewResultView(Result{
		Breadcrumb: "devtrack › status",
		Messages:   []string{"2026-09-27: draft — 0min"},
	}, 80, 20)
	view := v.View()
	if !strings.Contains(view, "2026-09-27: draft — 0min") {
		t.Fatalf("messages-only view missing message:\n%s", view)
	}
	if v.hasPages() {
		t.Fatal("no table data should leave hasTable false")
	}

	empty := NewResultView(Result{Breadcrumb: "devtrack › status"}, 80, 20)
	if !strings.Contains(empty.View(), resultEmpty) {
		t.Fatalf("empty result should show %q:\n%s", resultEmpty, empty.View())
	}
}

func TestResultViewRendersRaw(t *testing.T) {
	t.Parallel()

	v := NewResultView(Result{
		Breadcrumb: "devtrack › export",
		Raw:        `{"id":1,"name":"alpha"}`,
	}, 80, 20)

	if v.hasPages() {
		t.Fatal("raw-only result should leave hasTable false")
	}
	if !v.hasRaw {
		t.Fatal("non-empty Raw should set hasRaw true")
	}

	view := v.View()
	if !strings.Contains(view, `"id":1`) {
		t.Fatalf("view missing raw content:\n%s", view)
	}

	v.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !v.Closed() {
		t.Fatal("esc should close the raw result view")
	}
}

// TestResultViewStripsANSIFromCells pins that a pre-styled cell (as every
// existing Row-builder across termkit's consumers produces, e.g. a colored
// source badge) renders its plain text intact rather than corrupted —
// bubbles/table truncates/pads with runewidth.Truncate, which is not
// ANSI-aware and would otherwise cut a color escape sequence in half.
func TestResultViewStripsANSIFromCells(t *testing.T) {
	t.Parallel()

	styled := lipgloss.NewStyle().Foreground(lipgloss.Color("#38BDF8")).Bold(true).Render("official")
	table := Data{
		Headers: []string{lipgloss.NewStyle().Bold(true).Render("Source"), "Name", "Version"},
		Rows: [][]any{
			{styled, lipgloss.NewStyle().Bold(true).Render("go-grpc"), lipgloss.NewStyle().Faint(true).Render("1.2.0")},
		},
	}
	v := NewResultView(Result{Breadcrumb: "rsk › catalog", Tables: []Data{table}}, 40, 20)

	view := v.View()
	for _, want := range []string{"Source", "official", "go-grpc", "1.2.0"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q (ANSI stripping likely corrupted it):\n%q", want, view)
		}
	}
}

// TestResultViewSwitchesTables pins Tab/Shift+Tab cycling between multiple
// tables, the tab line's title/count, and that esc still closes regardless
// of which table is active.
func TestResultViewSwitchesTables(t *testing.T) {
	t.Parallel()

	v := NewResultView(Result{
		Breadcrumb: "rsk › status",
		Tables: []Data{
			{Title: "Project", Headers: []string{"Name"}, Rows: [][]any{{"go-grpc"}}},
			{Title: "Global", Headers: []string{"Name"}, Rows: [][]any{{"fastapi"}}},
			{Headers: []string{"Name"}, Rows: [][]any{{"untitled"}}},
		},
	}, 80, 20)

	view := v.View()
	if !strings.Contains(view, "Project (1/3)") {
		t.Fatalf("view missing first table's tab line:\n%s", view)
	}
	if !strings.Contains(view, "go-grpc") || strings.Contains(view, "fastapi") {
		t.Fatalf("view should show only the active table's rows:\n%s", view)
	}
	if !strings.Contains(view, resultHelpTabs) {
		t.Fatalf("view should mention tab-switching in the help line:\n%s", view)
	}

	v.Update(tea.KeyMsg{Type: tea.KeyTab})
	if !strings.Contains(v.View(), "Global (2/3)") {
		t.Fatalf("tab should switch to the second table:\n%s", v.View())
	}

	v.Update(tea.KeyMsg{Type: tea.KeyTab})
	if !strings.Contains(v.View(), "Table 3/3") {
		t.Fatalf("third table has no title, should fall back to Table 3/3:\n%s", v.View())
	}

	v.Update(tea.KeyMsg{Type: tea.KeyTab})
	if !strings.Contains(v.View(), "Project (1/3)") {
		t.Fatalf("tab should wrap back to the first table:\n%s", v.View())
	}

	v.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	if !strings.Contains(v.View(), "Table 3/3") {
		t.Fatalf("shift+tab should wrap back to the last table:\n%s", v.View())
	}

	v.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !v.Closed() {
		t.Fatal("esc should close the result view regardless of the active table")
	}
}

// TestResultViewRowAction pins that pressing a RowAction's Key reports a
// RowActionMsg for the row under the cursor (identified by Data.IDs, not
// the displayed cell), and that the action is mentioned in the help line.
func TestResultViewRowAction(t *testing.T) {
	t.Parallel()

	v := NewResultView(Result{
		Breadcrumb: "rsk › catalog",
		Tables: []Data{{
			Headers: []string{"Name"},
			Rows:    [][]any{{"go-grpc"}, {"go-architect"}},
			IDs:     []string{"go-grpc", "go-architect"},
			Actions: []RowAction{{Key: "i", Label: "install"}},
		}},
	}, 80, 20)

	if !strings.Contains(v.View(), "i install") {
		t.Fatalf("help line should mention the row action:\n%s", v.View())
	}

	v.Update(tea.KeyMsg{Type: tea.KeyDown})
	_, cmd := v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
	if cmd == nil {
		t.Fatal("pressing the action key should return a command")
	}
	msg, ok := cmd().(RowActionMsg)
	if !ok {
		t.Fatalf("command should produce a RowActionMsg, got %T", cmd())
	}
	if msg.ID != "go-architect" || msg.Key != "i" || msg.Row != 1 {
		t.Fatalf("RowActionMsg = %+v, want {Row:1 ID:go-architect Key:i}", msg)
	}
	if v.Closed() {
		t.Fatal("a row action should not close the result view")
	}
}
