package termkit

import (
	"fmt"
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
	if !strings.Contains(view, "tab next page") {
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

// TestResultViewSortsColumns pins the `s` cycle: none -> column 0 ascending ->
// column 0 descending -> column 1 ascending -> column 1 descending -> none.
func TestResultViewSortsColumns(t *testing.T) {
	t.Parallel()

	v := NewResultView(Result{
		Breadcrumb: "devtrack \u203a week",
		Tables: []Data{{
			Headers: []string{"NAME", "ID"},
			Rows:    [][]any{{"beta", 2}, {"alpha", 1}},
		}},
	}, 80, 20)
	press := func() { v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")}) }
	order := func(first, second string) bool {
		// Compare on plain text: ANSI escapes contain digits that would
		// otherwise match a numeric cell's value.
		view := StripANSI(v.View())
		return strings.Index(view, first) < strings.Index(view, second)
	}

	if !order("beta", "alpha") {
		t.Fatalf("initial order should be unsorted:\n%s", v.View())
	}
	if !strings.Contains(v.View(), "s sort") {
		t.Fatalf("help should offer the sort key:\n%s", v.View())
	}

	press()
	if !order("alpha", "beta") || !strings.Contains(v.View(), "sort NAME \u2191") {
		t.Fatalf("first sort should be NAME ascending:\n%s", v.View())
	}

	press()
	if !order("beta", "alpha") || !strings.Contains(v.View(), "sort NAME \u2193") {
		t.Fatalf("second sort should be NAME descending:\n%s", v.View())
	}

	press()
	if !order("1", "2") || !strings.Contains(v.View(), "sort ID \u2191") {
		t.Fatalf("third sort should be ID ascending:\n%s", v.View())
	}

	press()
	if !order("2", "1") || !strings.Contains(v.View(), "sort ID \u2193") {
		t.Fatalf("fourth sort should be ID descending:\n%s", v.View())
	}

	press()
	if !order("beta", "alpha") || !strings.Contains(v.View(), "s sort \u00b7") {
		t.Fatalf("fifth press should clear the sort:\n%s", v.View())
	}
}

// TestResultViewSortKeepsRowActionsAligned pins that sorting reorders Data.IDs
// alongside the rows, so a RowAction still reports the row under the cursor.
func TestResultViewSortKeepsRowActionsAligned(t *testing.T) {
	t.Parallel()

	v := NewResultView(Result{
		Breadcrumb: "rsk \u203a catalog",
		Tables: []Data{{
			Headers: []string{"Name"},
			Rows:    [][]any{{"beta"}, {"alpha"}},
			IDs:     []string{"id-beta", "id-alpha"},
			Actions: []RowAction{{Key: "i", Label: "install"}},
		}},
	}, 80, 20)

	v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")}) // Name ascending

	_, cmd := v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
	if cmd == nil {
		t.Fatal("pressing the action key should return a command")
	}
	msg, ok := cmd().(RowActionMsg)
	if !ok {
		t.Fatalf("command should produce a RowActionMsg, got %T", cmd())
	}
	if msg.ID != "id-alpha" || msg.Row != 0 {
		t.Fatalf("RowActionMsg = %+v, want the alpha row at the cursor", msg)
	}
}

// TestResultViewHeaderStaysVisibleWhileScrolling pins that the header is
// rendered above the scroll viewport, so it survives scrolling.
func TestResultViewHeaderStaysVisibleWhileScrolling(t *testing.T) {
	t.Parallel()

	rows := make([][]any, 40)
	for i := range rows {
		rows[i] = []any{fmt.Sprintf("row%02d", i)}
	}
	v := NewResultView(Result{
		Breadcrumb: "devtrack \u203a week",
		Tables:     []Data{{Headers: []string{"ITEM"}, Rows: rows}},
	}, 80, 8)

	for range 30 {
		v.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	if !strings.Contains(v.View(), "ITEM") {
		t.Fatalf("header should stay visible after scrolling:\n%s", v.View())
	}
	if strings.Contains(v.View(), "row00") {
		t.Fatalf("scrolling should have moved the first row off-screen:\n%s", v.View())
	}
}

func TestResultViewHelpCollapsesWhenNarrow(t *testing.T) {
	t.Parallel()

	data := []Data{{Headers: []string{"N"}, Rows: [][]any{{"x"}}}}
	wide := NewResultView(Result{Breadcrumb: "b", Tables: data}, 80, 20)
	if !strings.Contains(wide.View(), "back to the menu") {
		t.Fatalf("wide help should keep the long hint:\n%s", wide.View())
	}

	narrow := NewResultView(Result{Breadcrumb: "b", Tables: data}, 40, 20)
	view := narrow.View()
	if strings.Contains(view, "back to the menu") || strings.Contains(view, "scroll") {
		t.Fatalf("narrow help should drop the long hints:\n%s", view)
	}
	if !strings.Contains(view, "↑/↓") || !strings.Contains(view, "esc") {
		t.Fatalf("narrow help should keep the key tokens:\n%s", view)
	}
}

// TestResultViewSortKeepsIDsAlignedAcrossCycles pins that re-sorting starts
// from the original row/ID order, not the previous permutation.
func TestResultViewSortKeepsIDsAlignedAcrossCycles(t *testing.T) {
	t.Parallel()

	v := NewResultView(Result{Breadcrumb: "b", Tables: []Data{{
		Headers: []string{"N"},
		Rows:    [][]any{{"b"}, {"a"}, {"c"}},
		IDs:     []string{"ib", "ia", "ic"},
		Actions: []RowAction{{Key: "i", Label: "install"}},
	}}}, 80, 20)

	v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")}) // a, b, c
	v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")}) // c, b, a
	v.Update(tea.KeyMsg{Type: tea.KeyDown})                      // row 1 = b

	_, cmd := v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
	if cmd == nil {
		t.Fatal("action key should return a command")
	}
	msg, ok := cmd().(RowActionMsg)
	if !ok || msg.ID != "ib" {
		t.Fatalf("RowActionMsg = %+v (ok=%v), want the b row (ib)", msg, ok)
	}
}

func TestResultViewFiltersRows(t *testing.T) {
	t.Parallel()

	v := NewResultView(Result{Breadcrumb: "b", Tables: []Data{{
		Headers: []string{"N"},
		Rows:    [][]any{{"alpha"}, {"beta"}, {"gamma"}},
	}}}, 80, 20)

	v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	for _, r := range "al" {
		v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}

	view := v.View()
	if !strings.Contains(view, "alpha") || strings.Contains(view, "beta") || strings.Contains(view, "gamma") {
		t.Fatalf("filter should narrow to alpha:\n%s", view)
	}
	if !v.filtering {
		t.Fatal("typing should keep the filter input open")
	}

	v.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if v.filtering {
		t.Fatal("enter should apply and close the filter input")
	}
	if view := v.View(); !strings.Contains(view, "filter: al") {
		t.Fatalf("applied filter should be noted in the help:\n%s", view)
	}

	v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	v.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if view := v.View(); strings.Contains(view, "filter:") || !strings.Contains(view, "beta") {
		t.Fatalf("esc should clear the filter and restore the rows:\n%s", view)
	}
}

func TestResultViewFilterSyncsRowActions(t *testing.T) {
	t.Parallel()

	v := NewResultView(Result{Breadcrumb: "b", Tables: []Data{{
		Headers: []string{"N"},
		Rows:    [][]any{{"beta"}, {"alpha"}, {"gamma"}},
		IDs:     []string{"ib", "ia", "ig"},
		Actions: []RowAction{{Key: "i", Label: "install"}},
	}}}, 80, 20)

	v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	for _, r := range "alpha" {
		v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	v.Update(tea.KeyMsg{Type: tea.KeyEnter})

	_, cmd := v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
	if cmd == nil {
		t.Fatal("action key should return a command")
	}
	msg, ok := cmd().(RowActionMsg)
	if !ok || msg.ID != "ia" {
		t.Fatalf("RowActionMsg = %+v (ok=%v), want the alpha row (ia)", msg, ok)
	}
}

func TestResultViewFilterEscClearsWithoutClosing(t *testing.T) {
	t.Parallel()

	v := NewResultView(Result{Breadcrumb: "b", Tables: []Data{{
		Headers: []string{"N"}, Rows: [][]any{{"x"}},
	}}}, 80, 20)

	v.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	v.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if v.Closed() {
		t.Fatal("esc in the filter should clear it, not close the view")
	}
	if v.filtering {
		t.Fatal("esc should leave filter mode")
	}
}
