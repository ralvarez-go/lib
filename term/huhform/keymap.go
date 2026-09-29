package huhform

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/huh"

	"github.com/ralvarezdev/termkit"
)

// KeyMap builds a huh key map from termkit's, so forms answer the same keys as
// the rest of the session: Quit, next/previous field, and the confirm toggle.
// Bindings termkit has no equivalent for (select paging, filter) keep huh's
// defaults.
func KeyMap(k termkit.KeyMap) *huh.KeyMap {
	m := huh.NewDefaultKeyMap()
	m.Quit = withHelp(k.Quit, m.Quit)

	next := withHelp(join(k.Submit, k.NextField), m.Input.Next)
	prev := withHelp(k.PrevField, m.Input.Prev)
	m.Input.Next, m.Input.Prev = next, prev
	m.Select.Next, m.Select.Prev = next, prev
	m.Select.Up = withHelp(k.ListUp, m.Select.Up)
	m.Select.Down = withHelp(k.ListDown, m.Select.Down)
	m.Select.HalfPageUp = withHelp(k.ListPageUp, m.Select.HalfPageUp)
	m.Select.HalfPageDown = withHelp(k.ListPageDown, m.Select.HalfPageDown)
	m.Select.GotoTop = withHelp(k.ListTop, m.Select.GotoTop)
	m.Select.GotoBottom = withHelp(k.ListBottom, m.Select.GotoBottom)
	m.Select.Filter = withHelp(k.Filter, m.Select.Filter)
	m.Confirm.Next, m.Confirm.Prev = next, prev
	m.Confirm.Toggle = withHelp(join(k.Toggle, k.PrevOption, k.NextOption), m.Confirm.Toggle)

	return m
}

// join is a binding holding the keys of every binding in bs.
func join(bs ...key.Binding) key.Binding {
	var keys []string
	for _, b := range bs {
		keys = append(keys, b.Keys()...)
	}

	return key.NewBinding(key.WithKeys(keys...))
}

// withHelp gives b the help text of fallback, since termkit's bindings describe
// termkit's own screens.
func withHelp(b, fallback key.Binding) key.Binding {
	return key.NewBinding(key.WithKeys(b.Keys()...), key.WithHelp(strings.Join(b.Keys(), "/"), fallback.Help().Desc))
}
