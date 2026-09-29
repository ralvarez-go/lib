package termkit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/key"
)

// KeyMap is every key the termkit screens (session picker, confirm, form,
// result view) react to. Start from DefaultKeyMap and rebind what you need;
// hand the map to session.Config, ResultView.SetKeys, or form.Model.SetKeys.
//
// The session maps the picker's list navigation and filter onto bubbles/list,
// and huh's select navigation, paging, and filter onto the form selects; huh's
// remaining widgets keep their own defaults.
type KeyMap struct {
	// Quit exits the session from any screen.
	Quit key.Binding
	// Help toggles the picker's key overlay.
	Help key.Binding
	// PickerQuit exits from the picker.
	PickerQuit key.Binding
	// Open opens or runs the highlighted command.
	Open key.Binding
	// Rerun reopens the last command.
	Rerun key.Binding
	// Theme opens the palette picker.
	Theme key.Binding
	// ListUp and ListDown move the picker's cursor.
	ListUp   key.Binding
	ListDown key.Binding
	// Filter starts typing in the picker's filter.
	Filter key.Binding
	// ListPageUp and ListPageDown move a list half a page; ListTop and
	// ListBottom jump to its ends.
	ListPageUp   key.Binding
	ListPageDown key.Binding
	ListTop      key.Binding
	ListBottom   key.Binding
	// Yes confirms a destructive command.
	Yes key.Binding
	// No cancels a destructive command.
	No key.Binding
	// Close leaves a result view.
	Close key.Binding
	// NextPage and PrevPage switch result pages.
	NextPage key.Binding
	PrevPage key.Binding
	// Sort cycles the active result table's sort column and direction.
	Sort key.Binding
	// NextField and PrevField move between form fields.
	NextField key.Binding
	PrevField key.Binding
	// Submit advances to (and confirms) the end of a form.
	Submit key.Binding
	// Cancel abandons a form.
	Cancel key.Binding
	// Toggle flips a bool field or steps an enum back.
	Toggle key.Binding
	// PrevOption and NextOption step an enum field.
	PrevOption key.Binding
	NextOption key.Binding
}

// DefaultKeyMap is termkit's stock key scheme.
func DefaultKeyMap() KeyMap {
	bind := func(help string, keys ...string) key.Binding {
		return key.NewBinding(key.WithKeys(keys...), key.WithHelp(strings.Join(keys, ", "), help))
	}

	return KeyMap{
		Quit:         bind("quit", "ctrl+c"),
		Help:         bind("this help", "?"),
		PickerQuit:   bind("quit", "q"),
		Open:         bind("open / run", "enter"),
		Rerun:        bind("reopen the last command", "r"),
		Theme:        bind("choose a theme", "t"),
		ListUp:       bind("move up", "up", "k"),
		ListDown:     bind("move down", "down", "j"),
		Filter:       bind("filter the list", "/"),
		ListPageUp:   bind("half a page up", "ctrl+u"),
		ListPageDown: bind("half a page down", "ctrl+d"),
		ListTop:      bind("go to the top", "home", "g"),
		ListBottom:   bind("go to the bottom", "end", "G"),
		Yes:          bind("confirm", "y", "Y", "enter"),
		No:           bind("cancel", "n", "N", "esc", "q"),
		Close:        bind("back to the menu", "esc", "q"),
		NextPage:     bind("next page", "tab"),
		PrevPage:     bind("previous page", "shift+tab"),
		Sort:         bind("sort the table", "s"),
		NextField:    bind("next field", "tab", "down"),
		PrevField:    bind("previous field", "shift+tab", "up"),
		Submit:       bind("next / submit", "enter"),
		Cancel:       bind("cancel the form", "ctrl+c", "esc"),
		Toggle:       bind("toggle / cycle a field", " "),
		PrevOption:   bind("previous option", "left"),
		NextOption:   bind("next option", "right"),
	}
}

// Bindings maps each binding's config name to a pointer into k, so a consumer
// (or a config loader) can rebind by name.
func (k *KeyMap) Bindings() map[string]*key.Binding {
	return map[string]*key.Binding{
		"quit":           &k.Quit,
		"help":           &k.Help,
		"picker_quit":    &k.PickerQuit,
		"open":           &k.Open,
		"rerun":          &k.Rerun,
		"theme":          &k.Theme,
		"list_up":        &k.ListUp,
		"list_down":      &k.ListDown,
		"filter":         &k.Filter,
		"list_page_up":   &k.ListPageUp,
		"list_page_down": &k.ListPageDown,
		"list_top":       &k.ListTop,
		"list_bottom":    &k.ListBottom,
		"yes":            &k.Yes,
		"no":             &k.No,
		"close":          &k.Close,
		"next_page":      &k.NextPage,
		"prev_page":      &k.PrevPage,
		"sort":           &k.Sort,
		"next_field":     &k.NextField,
		"prev_field":     &k.PrevField,
		"submit":         &k.Submit,
		"cancel":         &k.Cancel,
		"toggle":         &k.Toggle,
		"prev_option":    &k.PrevOption,
		"next_option":    &k.NextOption,
	}
}

// Rebind replaces the keys of the binding called name (see Bindings), keeping
// its help description. It fails on an unknown name or an empty key list.
func (k *KeyMap) Rebind(name string, keys ...string) error {
	binding, ok := k.Bindings()[name]
	if !ok {
		return fmt.Errorf("unknown key binding %q", name)
	}
	if len(keys) == 0 {
		return fmt.Errorf("key binding %q needs at least one key", name)
	}

	desc := binding.Help().Desc
	*binding = key.NewBinding(key.WithKeys(keys...), key.WithHelp(strings.Join(keys, ", "), desc))

	return nil
}

// Matches reports whether the key string (a bubbletea KeyMsg.String()) triggers
// binding.
func Matches(binding key.Binding, pressed string) bool {
	return binding.Enabled() && slices.Contains(binding.Keys(), pressed)
}

// Label is a binding's primary key for compact hints ("esc"), spelling the
// spacebar key as "space"; use binding.Help().Key for the full list ("esc, q").
func Label(binding key.Binding) string {
	if keys := binding.Keys(); len(keys) > 0 {
		if keys[0] == " " {
			return "space"
		}

		return keys[0]
	}

	return ""
}

// BindingKeys lists a binding's keys for help text ("esc, ctrl+w"), spelling
// the spacebar key as "space" so it reads in a table or a hint.
func BindingKeys(binding key.Binding) string {
	keys := binding.Keys()
	labels := make([]string, len(keys))
	for i, k := range keys {
		if k == " " {
			k = "space"
		}
		labels[i] = k
	}

	return strings.Join(labels, ", ")
}
