package termkit

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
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
		Table:      &table,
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
}

func TestResultViewEscCloses(t *testing.T) {
	t.Parallel()

	table := Data{Headers: []string{"Day"}, Rows: [][]any{{"Mon"}}}
	v := NewResultView(Result{Breadcrumb: "devtrack › week", Table: &table}, 80, 20)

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
	if v.hasTable {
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

	if v.hasTable {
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
