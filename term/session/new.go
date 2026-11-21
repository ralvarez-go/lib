package session

import (
	"slices"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/spf13/cobra"

	"go.ralva.dev/lib/term"
	termformat "go.ralva.dev/lib/term/format"
	"go.ralva.dev/lib/term/huh"
)

// New builds a session for cfg.
func New(cfg Config) *Model {
	themes := themeNames(cfg.Themes)
	themeName, stored := storedTheme(cfg.Theme, themes)
	colors := cfg.Colors.OrDefault()
	if themeName != "" {
		colors = stored
	}

	keys, formOpts, runnable, prompt := cfg.defaults(colors)

	return &Model{
		colors:      colors,
		keys:        keys,
		formOpts:    formOpts,
		fieldOpts:   cfg.Fields,
		prompt:      prompt,
		mouse:       !cfg.DisableMouse,
		run:         cfg.Run,
		rowAction:   cfg.RowAction,
		history:     cfg.History,
		prefill:     cfg.Prefill,
		theme:       cfg.Theme,
		themes:      themes,
		themeName:   themeName,
		themeCursor: max(0, slices.Index(themes, themeName)),
		list:        cfg.picker(runnable, keys, colors),
		bar:         newProgressBar(colors),
		spin:        spinner.New(spinner.WithSpinner(spinner.Dot)),
		root:        cfg.Root,
		title:       cfg.Title,
		helpText:    cfg.Help,
		width:       defaultWidth,
		height:      defaultHeight,
		screen:      screenPicker,
		accessible:  cfg.Accessible,
	}
}

// defaults fills what a session cannot invent from its fields: which commands
// are runnable, the keymap the form shares, and the confirm prompt.
func (cfg Config) defaults(
	colors termformat.Theme,
) (keys term.KeyMap, formOpts huh.Options, runnable func(*cobra.Command) bool, prompt string) {
	runnable = cfg.Runnable
	if runnable == nil {
		runnable = term.IsTableView
	}

	keys = term.DefaultKeyMap()
	if cfg.Keys != nil {
		keys = *cfg.Keys
	}

	formOpts = cfg.Form
	if formOpts.Keys == nil {
		formOpts.Keys = &keys
	}
	formOpts.Colors = colors

	prompt = cfg.ConfirmPrompt
	if prompt == "" {
		prompt = "Run %s?"
	}

	return keys, formOpts, runnable, prompt
}

// picker builds the command list: the runnable commands, the caller's history
// floated to the top, and the list's bindings pointed at the session's keymap.
func (cfg Config) picker(runnable func(*cobra.Command) bool, keys term.KeyMap, colors termformat.Theme) list.Model {
	built := buildItems(cfg.Root, runnable)
	if cfg.History != nil {
		recent := cfg.History.Recent()
		if cfg.MaxRecent > 0 && len(recent) > cfg.MaxRecent {
			recent = recent[:cfg.MaxRecent]
		}
		built = floatRecent(built, recent)
	}
	items := make([]list.Item, len(built))
	for i, it := range built {
		items[i] = it
	}

	l := list.New(
		items,
		newGroupDelegate(colors),
		orDefault(cfg.ListWidth, listWidth),
		orDefault(cfg.ListHeight, listHeight),
	)
	l.Title = cfg.PickerTitle
	if l.Title == "" {
		l.Title = cfg.Title + " — pick a command"
	}
	// The session owns quitting (Keys.PickerQuit / Keys.Quit); the list's own
	// q/esc/ctrl+c bindings would bypass a rebinding.
	// (Key-less bindings: the list re-enables SetEnabled(false) ones itself.)
	l.KeyMap.Quit = key.NewBinding()
	l.KeyMap.ForceQuit = key.NewBinding()
	// Picker navigation and filtering are term bindings, so a rebinding
	// reaches them like the rest of the keymap.
	l.KeyMap.CursorUp = asListBinding(keys.ListUp)
	l.KeyMap.CursorDown = asListBinding(keys.ListDown)
	l.KeyMap.NextPage = asListBinding(keys.ListPageDown)
	l.KeyMap.PrevPage = asListBinding(keys.ListPageUp)
	l.KeyMap.Filter = asListBinding(keys.Filter)
	l.KeyMap.GoToStart = asListBinding(keys.ListTop)
	l.KeyMap.GoToEnd = asListBinding(keys.ListBottom)
	l.SetFilteringEnabled(true)
	l.SetShowHelp(true)
	tintPaginator(&l, colors)

	return l
}

// orDefault is n, or fallback when n is not positive.
func orDefault(n, fallback int) int {
	if n > 0 {
		return n
	}

	return fallback
}

// asListBinding converts a term binding to the bubbles list's shape, keeping
// the keys and help text.
func asListBinding(binding key.Binding) key.Binding {
	return key.NewBinding(
		key.WithKeys(binding.Keys()...),
		key.WithHelp(binding.Help().Key, binding.Help().Desc),
	)
}
