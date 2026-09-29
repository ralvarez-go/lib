package termkit_test

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ralvarezdev/termkit"
)

func TestRebindReplacesKeysAndKeepsHelp(t *testing.T) {
	t.Parallel()

	keys := termkit.DefaultKeyMap()
	desc := keys.Close.Help().Desc

	if err := keys.Rebind("close", "x", "ctrl+w"); err != nil {
		t.Fatalf("Rebind: %v", err)
	}
	if !termkit.Matches(keys.Close, "x") || termkit.Matches(keys.Close, "esc") {
		t.Fatalf("close keys = %v, want x/ctrl+w only", keys.Close.Keys())
	}
	if keys.Close.Help().Desc != desc {
		t.Fatalf("help desc = %q, want %q kept", keys.Close.Help().Desc, desc)
	}
	if termkit.Label(keys.Close) != "x" {
		t.Fatalf("label = %q, want the primary key", termkit.Label(keys.Close))
	}
}

func TestRebindRejectsUnknownNamesAndEmptyKeys(t *testing.T) {
	t.Parallel()

	keys := termkit.DefaultKeyMap()
	if err := keys.Rebind("nope", "x"); err == nil {
		t.Error("unknown binding should fail")
	}
	if err := keys.Rebind("close"); err == nil {
		t.Error("an empty key list should fail")
	}
}

func TestEveryBindingHasKeysByDefault(t *testing.T) {
	t.Parallel()

	keys := termkit.DefaultKeyMap()
	for name, binding := range keys.Bindings() {
		if len(binding.Keys()) == 0 || binding.Help().Desc == "" {
			t.Errorf("binding %q lacks keys or help", name)
		}
	}
}

func TestResultViewHonorsRebindingClose(t *testing.T) {
	t.Parallel()

	view := termkit.NewResultView(termkit.Result{Messages: []string{"hi"}}, 80, 24)
	keys := termkit.DefaultKeyMap()
	if err := keys.Rebind("close", "x"); err != nil {
		t.Fatal(err)
	}
	view.SetKeys(keys)

	view.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if view.Closed() {
		t.Fatal("esc should no longer close the view")
	}
	view.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if !view.Closed() {
		t.Fatal("x should close the view")
	}
}

func TestBindingKeysAndLabelSpellSpace(t *testing.T) {
	t.Parallel()

	keys := termkit.DefaultKeyMap()

	if got := termkit.BindingKeys(keys.Toggle); got != "space" {
		t.Fatalf("BindingKeys(Toggle) = %q, want space", got)
	}
	if got := termkit.Label(keys.Toggle); got != "space" {
		t.Fatalf("Label(Toggle) = %q, want space", got)
	}
	if got := termkit.BindingKeys(keys.ListUp); got != "up, k" {
		t.Fatalf("BindingKeys(ListUp) = %q, want \"up, k\"", got)
	}
	if got := termkit.Label(keys.ListUp); got != "up" {
		t.Fatalf("Label(ListUp) = %q, want up", got)
	}
}
