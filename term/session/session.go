// Package session is the shared interactive shell for termkit CLIs: it lists a
// cobra command tree, collects a selected command's flags with termkit/form +
// huh, runs it in-process under a termkit.Capture, and pages the captured
// tables and charts with termkit.ResultView.
//
// It exists so devtrack, rsk, and the finance CLI stop rebuilding the same
// picker → form → result screens (and the chrome around them) per repo; a
// consumer supplies only its command tree and how to run a command captured.
package session

import (
	"context"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/ralvarezdev/termkit"
	"github.com/ralvarezdev/termkit/form"
	"github.com/ralvarezdev/termkit/huhform"
	"github.com/ralvarezdev/termkit/markdown"
)

type (
	// RunFunc runs one command in-process under the consumer's capture wiring
	// and returns what it captured. ctx is the session's base context (set by
	// Run), so canceling it cancels an in-flight command. Consumers adapt their
	// own output layer to a termkit.Capture (see the finance CLI's reporter, or
	// devtrack's output.WithCapture).
	RunFunc func(ctx context.Context, target *cobra.Command, argv []string) (*termkit.Capture, error)

	// RowActionEvent is what a fired row action carries into a RowAction
	// resolver: the source command whose result is showing, the full argv that
	// run used (program name first, so a resolver can carry a scope flag such
	// as --global over), the captured page the action fired on (its Title
	// often carries the scope), the selected row's Data.IDs entry (empty when
	// the table set none), and the pressed termkit.RowAction.Key.
	RowActionEvent struct {
		Source     *cobra.Command
		Table      termkit.Data
		ID         string
		Key        string
		SourceArgv []string
	}

	// RowAction resolves a fired row action into the command to run and the
	// extra arguments to run it with. The returned args are appended to
	// target's command path, exactly as if typed after it on the shell.
	// Returning ok=false ignores the key, and a nil RowAction leaves row
	// actions inert.
	RowAction func(ev RowActionEvent) (target *cobra.Command, args []string, ok bool)

	// Config configures a session.
	Config struct {
		// History, when set, orders the picker recently-used-first and is told
		// about every command the session runs. Nil keeps tree order.
		History History
		// Root is the cobra root whose subtree is listed.
		Root *cobra.Command
		// Run executes a selected command and returns its capture. Required.
		Run RunFunc
		// Runnable decides which commands the picker offers. Nil means
		// termkit.IsTableView (read-only commands marked with MarkTableView).
		Runnable func(*cobra.Command) bool
		// RowAction dispatches the result view's row actions (a captured
		// table's Data.Actions): a pressed key is resolved to a target command
		// and run through the same Run and result paging as a picked command.
		// Nil leaves the fired keys inert.
		RowAction RowAction
		// Title is the picker's title (usually the binary name).
		Title string
		// Help is extra Markdown shown above the generated key table in the
		// `?` overlay (e.g. a short "about" section). Optional.
		Help string
		// Keys rebinds the session's keys, the result view's, and the forms'
		// (nil means termkit.DefaultKeyMap).
		Keys *termkit.KeyMap
		// PickerTitle replaces the picker's heading (default "<Title> — pick a
		// command").
		PickerTitle string
		// ConfirmPrompt is the destructive-command question, with one %s for
		// the command line (default "Run %s?").
		ConfirmPrompt string
		// Fields extends flag→field inference (extra secret and date names).
		Fields form.Options
		// Form tunes the huh forms (theme, labels, filter threshold). Its Keys
		// default to the session's Keys.
		Form huhform.Options
		// ListWidth and ListHeight size the picker before the terminal reports
		// its size (defaults 60 × 16).
		ListWidth  int
		ListHeight int
		// MaxRecent caps how many recently used commands float to the top
		// (zero means all of them).
		MaxRecent int
		// DisableMouse turns off mouse support.
		DisableMouse bool
		// Accessible renders huh forms in accessible mode and skips the
		// alternate screen. It is a default: Run's accessible argument may
		// also enable it.
		Accessible bool
		// Prefill, when set, remembers each command's field values between
		// runs and seeds the form with them. Secrets are never stored. The
		// session does no I/O; termkit/prefs is an optional file store.
		Prefill Prefill
		// Colors is the theme the session draws in (default TokyoNight). It
		// also colors the forms and the result view, overriding Form.Colors.
		Colors termkit.Theme
		// Theme, when set, remembers the theme a user picks from the theme
		// screen (Keys.Theme) and applies the stored one when the session is
		// built, in place of Colors.
		Theme ThemeStore
		// Themes names the themes the theme screen offers (default: every
		// built-in theme, sorted).
		Themes []string
	}

	// History remembers which commands a user ran, so the picker can float
	// them up. The session does no file I/O itself; a consumer persists it
	// (termkit/history is an optional JSON file store).
	History interface {
		// Recent returns command paths (as shown in the picker), most recent
		// first.
		Recent() []string
		// Record notes that the command at path was just run.
		Record(path string)
	}

	// Prefill remembers a command's field values between runs, so the form
	// seeds from the last entry. The session does no I/O; a consumer persists
	// it (termkit/prefs is an optional file store).
	Prefill interface {
		// Values returns the remembered values for command, keyed by field
		// name (empty when none).
		Values(command string) map[string]string
		// SetValue remembers value for command's field (an empty value forgets
		// it).
		SetValue(command, field, value string)
	}

	// ThemeStore remembers the palette a user picks in the theme screen.
	ThemeStore interface {
		// Theme returns the remembered palette name, or "".
		Theme() string
		// SetTheme remembers name.
		SetTheme(name string)
	}

	// item is one runnable command in the picker.
	item struct {
		cmd   *cobra.Command
		path  string
		group string
	}

	// groupDelegate renders the picker with real section headers: the first
	// visible item of each cobra group is preceded by its group title, every
	// other item by a blank line, so each item occupies groupItemHeight rows.
	groupDelegate struct {
		list.DefaultDelegate
		colors termkit.Theme
	}

	// runProgress is the Progress the session hands a running command. The
	// command may report from any goroutine, so every field is read and written
	// under the mutex (the UI renders from the event loop).
	runProgress struct {
		mu    sync.Mutex
		done  int
		total int
		label string
	}

	// screen is which of the session's screens is showing.
	screen int

	// runMsg reports a finished captured run back to the session.
	runMsg struct {
		capture *termkit.Capture
		err     error
	}

	// toast is a transient outcome shown over the picker's footer; it retires
	// itself after a few seconds (toastErrorDuration for a failure).
	toast struct {
		text string
		kind toastKind
		id   int
	}

	// toastKind styles and times a toast.
	toastKind int

	// toastExpireMsg retires the toast with id, when it is still the current
	// one: a later toast bumps the id, so a stale tick is ignored.
	toastExpireMsg struct{ id int }

	// Model is the whole interactive session.
	Model struct {
		colors       termkit.Theme
		list         list.Model
		keys         termkit.KeyMap
		formOpts     huhform.Options
		fieldOpts    form.Options
		prompt       string
		history      History
		rowAction    RowAction
		run          RunFunc
		root         *cobra.Command
		target       *cobra.Command
		capture      *termkit.Capture
		rowArgv      []string
		lastArgv     []string
		resultSource *cobra.Command
		form         *huhform.Form
		result       *termkit.ResultView
		resultErr    error
		title        string
		crumb        string
		helpText     string
		toast        toast
		prefill      Prefill
		theme        ThemeStore
		themes       []string
		themeName    string
		themeCursor  int
		progress     runProgress
		bar          progress.Model
		spin         spinner.Model
		width        int
		height       int
		toastSeq     int
		screen       screen
		returnTo     screen
		accessible   bool
		mouse        bool
		running      bool
		help         bool
	}
)

const (
	screenPicker screen = iota
	screenForm
	screenRunning
	screenResult
	screenConfirm
	screenTheme
)

const (
	listWidth     = 60
	listHeight    = 16
	minListHeight = 6
	defaultWidth  = 80
	defaultHeight = 24
	// chromeRows is the non-list vertical space (title + footer).
	chromeRows = 2
	// groupItemHeight is the rows each picker item occupies under
	// groupDelegate: a header (or blank) line, the title, and the description.
	groupItemHeight = 3
	// minProgressWidth is the narrowest the running screen's progress bar is
	// allowed to shrink to.
	minProgressWidth = 10
)

const (
	toastSuccess toastKind = iota
	toastError
)

const (
	// toastDuration is how long a success toast shows before the picker
	// returns to its key hint; errors stay twice as long.
	toastDuration      = 4 * time.Second
	toastErrorDuration = 8 * time.Second
)

// String returns the screen's name, for debugging.
func (s screen) String() string {
	switch s {
	case screenPicker:
		return "picker"
	case screenForm:
		return "form"
	case screenRunning:
		return "running"
	case screenResult:
		return "result"
	case screenConfirm:
		return "confirm"
	case screenTheme:
		return "theme"
	default:
		return "screen(" + strconv.Itoa(int(s)) + ")"
	}
}

// New builds a session for cfg.
func New(cfg Config) *Model {
	runnable := cfg.Runnable
	if runnable == nil {
		runnable = termkit.IsTableView
	}

	keys := termkit.DefaultKeyMap()
	if cfg.Keys != nil {
		keys = *cfg.Keys
	}
	formOpts := cfg.Form
	if formOpts.Keys == nil {
		formOpts.Keys = &keys
	}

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

	colors := cfg.Colors.OrDefault()
	l := list.New(items, newGroupDelegate(colors), orDefault(cfg.ListWidth, listWidth), orDefault(cfg.ListHeight, listHeight))
	l.Title = cfg.PickerTitle
	if l.Title == "" {
		l.Title = cfg.Title + " — pick a command"
	}
	// The session owns quitting (Keys.PickerQuit / Keys.Quit); the list's own
	// q/esc/ctrl+c bindings would bypass a rebinding.
	// (Key-less bindings: the list re-enables SetEnabled(false) ones itself.)
	l.KeyMap.Quit = key.NewBinding()
	l.KeyMap.ForceQuit = key.NewBinding()
	// Picker navigation and filtering are termkit bindings, so a rebinding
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

	prompt := cfg.ConfirmPrompt
	if prompt == "" {
		prompt = "Run %s?"
	}

	themes := themeNames(cfg.Themes)
	themeName, stored := storedTheme(cfg.Theme, themes)
	if themeName != "" {
		colors = stored
		tintPaginator(&l, colors)
		l.SetDelegate(newGroupDelegate(colors))
	}
	formOpts.Colors = colors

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
		list:        l,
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

// orDefault is n, or fallback when n is not positive.
func orDefault(n, fallback int) int {
	if n > 0 {
		return n
	}

	return fallback
}

// asListBinding converts a termkit binding to the bubbles list's shape, keeping
// the keys and help text.
func asListBinding(binding key.Binding) key.Binding {
	return key.NewBinding(
		key.WithKeys(binding.Keys()...),
		key.WithHelp(binding.Help().Key, binding.Help().Desc),
	)
}

// Run runs the session as a bubbletea program. ctx is the base context for
// every command the session runs, so canceling it cancels an in-flight run.
// accessible enables huh's accessible mode and skips the alternate screen; it
// is OR-ed with Config.Accessible.
func (m *Model) Run(ctx context.Context, accessible bool) error {
	m.bindContext(ctx)
	if accessible {
		m.accessible = true
	}

	var opts []tea.ProgramOption
	if m.mouse {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	if !m.accessible {
		opts = append(opts, tea.WithAltScreen())
	}
	if _, err := tea.NewProgram(m, opts...).Run(); err != nil {
		return fmt.Errorf("run session: %w", err)
	}

	return nil
}

// bindContext makes every subsequent run use ctx, without storing a context on
// the model (a context belongs in function arguments, not struct state).
func (m *Model) bindContext(ctx context.Context) {
	inner := m.run
	m.run = func(_ context.Context, target *cobra.Command, argv []string) (*termkit.Capture, error) {
		return inner(termkit.WithProgress(ctx, &m.progress), target, argv)
	}
}

// commands collects the runnable commands in root's subtree, in order,
// recursing through groups (which aren't runnable themselves) and through
// runnable commands that have subcommands of their own, so a view like
// "catalog" and its "catalog bundles" both appear.
func commands(root *cobra.Command, runnable func(*cobra.Command) bool) []*cobra.Command {
	var found []*cobra.Command
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, child := range cmd.Commands() {
			if child.Hidden || child.Deprecated != "" {
				continue
			}
			if isGroup(child) {
				walk(child)

				continue
			}
			if runnable(child) {
				found = append(found, child)
			}
			walk(child)
		}
	}
	walk(root)

	return found
}

// buildItems lists the runnable commands as picker items, ordered by root's
// cobra groups (ungrouped last, otherwise tree order). A group holding a single
// runnable command is collapsed to the group's own path.
func buildItems(root *cobra.Command, runnable func(*cobra.Command) bool) []item {
	cmds := commands(root, runnable)
	rank := make(map[*cobra.Command]int, len(cmds))
	items := make([]item, 0, len(cmds))
	for _, cmd := range cmds {
		top := topLevel(root, cmd)
		title, idx := groupOf(root, top)
		rank[cmd] = idx
		items = append(items, item{
			cmd:   cmd,
			path:  collapsedPath(root, cmd, runnable),
			group: title,
		})
	}
	sort.SliceStable(items, func(i, j int) bool { return rank[items[i].cmd] < rank[items[j].cmd] })

	return items
}

// floatRecent moves the items whose path is in recent to the front, in recent's
// order, keeping the rest in their existing order.
func floatRecent(items []item, recent []string) []item {
	byPath := make(map[string]item, len(items))
	for _, it := range items {
		byPath[it.path] = it
	}

	out := make([]item, 0, len(items))
	seen := make(map[string]bool, len(recent))
	for _, path := range recent {
		if it, ok := byPath[path]; ok && !seen[path] {
			seen[path] = true
			out = append(out, it)
		}
	}
	for _, it := range items {
		if !seen[it.path] {
			out = append(out, it)
		}
	}

	return out
}

// topLevel is the ancestor of cmd (or cmd itself) directly below root.
func topLevel(root, cmd *cobra.Command) *cobra.Command {
	top := cmd
	for top.Parent() != nil && top.Parent() != root {
		top = top.Parent()
	}

	return top
}

// groupOf is the title and position of top's cobra group on root; ungrouped
// commands get an empty title and sort after every group.
func groupOf(root, top *cobra.Command) (title string, rank int) {
	groups := root.Groups()
	for i, g := range groups {
		if g.ID == top.GroupID {
			return g.Title, i
		}
	}

	return "", len(groups)
}

// collapsedPath is cmd's path, cut at the first ancestor group that holds only
// this one runnable command ("report" instead of "report cashflow").
func collapsedPath(root, cmd *cobra.Command, runnable func(*cobra.Command) bool) string {
	var chain []*cobra.Command
	for c := cmd; c != nil && c != root && c.Parent() != nil; c = c.Parent() {
		chain = append([]*cobra.Command{c}, chain...)
	}
	for _, c := range chain[:max(0, len(chain)-1)] {
		// A runnable ancestor is an entry of its own: collapsing onto it would
		// list the same path twice.
		if isGroup(c) && len(commands(c, runnable)) == 1 {
			return pathBelow(root, c)
		}
	}

	return pathBelow(root, cmd)
}

// isGroup reports whether cmd only groups subcommands and has no action of its
// own.
func isGroup(cmd *cobra.Command) bool {
	return cmd.RunE == nil && cmd.Run == nil
}

// pathBelow is cmd's path after root ("report cashflow").
func pathBelow(root, cmd *cobra.Command) string {
	var parts []string
	for c := cmd; c != nil && c != root && c.Parent() != nil; c = c.Parent() {
		parts = append([]string{c.Name()}, parts...)
	}

	return strings.Join(parts, " ")
}

// argvPath is the full path including the root name.
func argvPath(root, cmd *cobra.Command) []string {
	return append([]string{root.Name()}, strings.Fields(pathBelow(root, cmd))...)
}

// Title implements list.Item.
func (i item) Title() string { return i.path }

// Description implements list.Item: the command's short help. The cobra group
// is drawn as a section header by groupDelegate, not folded in here.
func (i item) Description() string { return i.cmd.Short }

// FilterValue implements list.Item.
func (i item) FilterValue() string { return i.path }

// newGroupDelegate builds a group-aware delegate on top of the default one,
// sized so the header line fits one row per item.
func newGroupDelegate(colors termkit.Theme) groupDelegate {
	delegate := list.NewDefaultDelegate()
	delegate.SetHeight(groupItemHeight)
	delegate.SetSpacing(0)
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.Foreground(colors.Accent)
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.Foreground(colors.Accent)

	return groupDelegate{DefaultDelegate: delegate, colors: colors}
}

// tintPaginator bakes the theme into the list's page indicator: the dots are
// rendered from strings the paginator captured at construction, so they are
// recolored here, while the arabic fallback is styled at render time.
func tintPaginator(l *list.Model, colors termkit.Theme) {
	l.Paginator.ActiveDot = l.Styles.ActivePaginationDot.Foreground(colors.Accent).String()
	l.Paginator.InactiveDot = l.Styles.InactivePaginationDot.Foreground(colors.Muted).String()
	l.Styles.ArabicPagination = l.Styles.ArabicPagination.Foreground(colors.Muted)
}

// Render draws the group header (or a blank line) above the default title and
// description rendering.
func (d groupDelegate) Render(w io.Writer, m list.Model, index int, entry list.Item) {
	prefix := "\n"
	if it, ok := entry.(item); ok && it.group != "" && d.startsGroup(m, index, it.group) {
		prefix = d.colors.SectionHeaderStyle().Render(it.group) + "\n"
	}
	_, _ = fmt.Fprint(w, prefix)

	d.DefaultDelegate.Render(w, m, index, entry)
}

// startsGroup reports whether the item at index opens a new group: it is the
// first visible item, or the previous visible item belongs to another group.
func (d groupDelegate) startsGroup(m list.Model, index int, group string) bool {
	if index == 0 {
		return true
	}
	visible := m.VisibleItems()
	if index-1 >= len(visible) {
		return true
	}
	previous, ok := visible[index-1].(item)

	return !ok || previous.group != group
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// String returns the toast kind's name, for debugging.
func (k toastKind) String() string {
	switch k {
	case toastSuccess:
		return "success"
	case toastError:
		return "error"
	default:
		return "toast(" + strconv.Itoa(int(k)) + ")"
	}
}

// Update implements tea.Model.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = typed.Width, typed.Height
		m.list.SetSize(typed.Width, max(minListHeight, typed.Height-chromeRows))
		m.bar.Width = max(minProgressWidth, typed.Width-2)
		// A narrow terminal drops the list's own (verbose) help.
		m.list.SetShowHelp(!termkit.IsNarrow(typed.Width))
		cmd := m.forward(msg)

		return m, cmd
	case spinner.TickMsg:
		if !m.running {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)

		return m, cmd
	case toastExpireMsg:
		if typed.id == m.toast.id {
			m.toast = toast{}
		}

		return m, nil
	case runMsg:
		return m.finish(typed)
	case termkit.RowActionMsg:
		return m.handleRowAction(typed)
	case tea.KeyMsg:
		return m.handleKey(typed)
	default:
		cmd := m.forward(msg)

		return m, cmd
	}
}

// forward passes a message to the active embedded model (huh form, the
// picker's list, or result view) and returns the command it asks the runtime
// to run.
func (m *Model) forward(msg tea.Msg) tea.Cmd {
	if m.screen == screenPicker {
		// The list filters asynchronously: FilterMatchesMsg (and the filter
		// input's cursor blink) arrive as messages, so they must reach the
		// list or "/" would accept text and never narrow the list.
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)

		return cmd
	}
	if m.screen == screenForm && m.form != nil {
		return m.stepForm(msg)
	}
	if m.screen == screenResult && m.result != nil {
		_, cmd := m.result.Update(msg)

		return cmd
	}

	return nil
}

//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) handleKey(press tea.KeyMsg) (tea.Model, tea.Cmd) {
	if termkit.Matches(m.keys.Quit, press.String()) {
		return m, tea.Quit
	}
	if termkit.Matches(m.keys.Help, press.String()) && m.screen == screenPicker {
		m.help = !m.help

		return m, nil
	}
	if m.help {
		m.help = false

		return m, nil
	}

	switch m.screen {
	case screenPicker:
		return m.updatePicker(press)
	case screenForm:
		return m.updateForm(press)
	case screenResult:
		return m.updateResult(press)
	case screenConfirm:
		return m.updateConfirm(press)
	case screenTheme:
		return m.updateTheme(press)
	default:
		return m, nil
	}
}

//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) updatePicker(press tea.KeyMsg) (tea.Model, tea.Cmd) {
	if termkit.Matches(m.keys.PickerQuit, press.String()) && m.list.FilterState() != list.Filtering {
		return m, tea.Quit
	}
	if termkit.Matches(m.keys.Rerun, press.String()) && m.list.FilterState() != list.Filtering {
		if last, ok := m.lastRun(); ok {
			return m.start(last.cmd)
		}

		return m, nil
	}
	if termkit.Matches(m.keys.Open, press.String()) && m.list.FilterState() != list.Filtering {
		if selected, ok := m.list.SelectedItem().(item); ok {
			return m.start(selected.cmd)
		}

		return m, nil
	}
	if termkit.Matches(m.keys.Theme, press.String()) && m.list.FilterState() != list.Filtering && len(m.themes) > 0 {
		m.themeCursor = max(0, slices.Index(m.themes, m.themeName))
		m.screen = screenTheme

		return m, nil
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(press)

	return m, cmd
}

// start opens the form for target, or runs it straight away when it has no
// flags to collect.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) start(target *cobra.Command) (tea.Model, tea.Cmd) {
	m.target = target
	m.toast = toast{}
	m.rowArgv = nil
	m.returnTo = screenPicker

	fields := append(m.fieldOpts.FieldsFromArgs(target), m.fieldOpts.FieldsFromCommand(target)...)
	if len(fields) == 0 {
		m.form = nil

		return m.confirmOrRun()
	}

	m.form = huhform.NewWith(fields, time.Now(), m.formOpts)
	if m.prefill != nil {
		m.prefillForm()
		m.form.Reset() // rebuild the widgets seeded from the prefilled values
	}
	if m.accessible {
		m.form.Form = m.form.Form.WithAccessible(true)
	}
	m.screen = screenForm

	return m, m.form.Form.Init()
}

//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) updateForm(press tea.KeyMsg) (tea.Model, tea.Cmd) {
	cmd := m.stepForm(press)

	return m, cmd
}

// stepForm feeds msg to the huh form and follows its lifecycle. huh finishes a
// form asynchronously (next field, next group, completed): every step after
// the key press is a command returned by Update, so that command must reach
// the runtime, and completion can arrive on any message, not only a key press.
func (m *Model) stepForm(msg tea.Msg) tea.Cmd {
	_, cmd := m.form.Form.Update(msg)
	if m.form.Completed() {
		m.recordPrefill()
		_, run := m.confirmOrRun()

		return run
	}
	if m.form.Aborted() {
		m.screen = screenPicker

		return nil
	}

	return cmd
}

//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) updateResult(press tea.KeyMsg) (tea.Model, tea.Cmd) {
	_, cmd := m.result.Update(press)
	if m.result.Closed() {
		if m.resultErr != nil {
			cmd = m.showPicker(toast{kind: toastError, text: m.resultErr.Error()})
			m.resultErr = nil
		} else {
			cmd = m.showPicker(toast{kind: toastSuccess, text: m.crumb})
		}
	}

	return m, cmd
}

// handleRowAction turns a row action fired in the result view into a run of the
// command its resolver names, with the row's arguments. The run reuses the
// session's capture, spinner, destructive confirm, and result paging, so a row
// action behaves like picking the target from the picker and typing the row in.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) handleRowAction(msg termkit.RowActionMsg) (tea.Model, tea.Cmd) {
	if m.rowAction == nil || m.screen != screenResult || m.capture == nil {
		return m, nil
	}
	tables := m.capture.Tables()
	if msg.Table < 0 || msg.Table >= len(tables) {
		return m, nil
	}
	source := m.resultSource
	if source == nil {
		source = m.target
	}
	ev := RowActionEvent{
		Source:     source,
		SourceArgv: m.lastArgv,
		Table:      tables[msg.Table],
		ID:         msg.ID,
		Key:        msg.Key,
	}
	target, args, ok := m.rowAction(ev)
	if !ok || target == nil {
		return m, nil
	}
	m.target = target
	m.form = nil
	m.rowArgv = append(argvPath(m.root, target), args...)
	m.returnTo = screenResult

	return m.confirmOrRun()
}

// argv is the selected command's full argument vector: a row action's explicit
// argv, else the command path plus the form's flags.
func (m *Model) argv() []string {
	if m.rowArgv != nil {
		return m.rowArgv
	}
	argv := argvPath(m.root, m.target)
	if m.form != nil {
		argv = m.form.Argv(argv)
	}

	return argv
}

// displayArgv is argv with secret values masked, for the breadcrumb and prompts.
func (m *Model) displayArgv() []string {
	if m.rowArgv != nil {
		return m.rowArgv
	}
	argv := argvPath(m.root, m.target)
	if m.form != nil {
		argv = m.form.DisplayArgv(argv)
	}

	return argv
}

// confirmOrRun asks for confirmation before a destructive command, unless its
// argv already carries --yes; anything else runs straight away.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) confirmOrRun() (tea.Model, tea.Cmd) {
	if termkit.IsDestructive(m.target) && !slices.ContainsFunc(m.argv(), isYesFlag) {
		m.crumb = strings.Join(m.displayArgv(), " ")
		m.screen = screenConfirm

		return m, nil
	}

	cmd := m.execute()

	return m, cmd
}

// isYesFlag reports whether arg is an explicit --yes / -y (true) flag.
func isYesFlag(arg string) bool {
	return arg == "--yes" || arg == "--yes=true" || arg == "-y"
}

//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) updateConfirm(press tea.KeyMsg) (tea.Model, tea.Cmd) {
	pressed := press.String()
	switch {
	case termkit.Matches(m.keys.Yes, pressed):
		cmd := m.execute()

		return m, cmd
	case termkit.Matches(m.keys.No, pressed):
		// Canceling a destructive row action returns to the result it fired
		// from, whose source command must not be left pointing at the target.
		if m.returnTo == screenResult && m.resultSource != nil {
			m.target = m.resultSource
		}
		m.screen = m.returnTo
		m.returnTo = screenPicker
	}

	return m, nil
}

// run executes the selected command captured, showing the spinner meanwhile.
func (m *Model) execute() tea.Cmd {
	target := m.target
	argv := m.argv()
	if m.form != nil {
		// A previous run's field errors are stale now; a fresh failure
		// re-records them.
		m.form.ClearErrors()
	}
	m.crumb = strings.Join(m.displayArgv(), " ")
	m.lastArgv = argv
	m.progress.reset()
	m.running = true
	m.screen = screenRunning

	return tea.Batch(m.spin.Tick, func() tea.Msg { return m.runCaptured(target, argv) })
}

// runCaptured runs target captured, with the session's progress reporter in
// the context so a long command can report how far it has gotten.
func (m *Model) runCaptured(target *cobra.Command, argv []string) runMsg {
	// run is context-bound by Run when the session starts; before that it is
	// the raw Config.Run, for which Background is the sane default.
	ctx := termkit.WithProgress(context.Background(), &m.progress)
	capture, err := m.run(ctx, target, argv)

	return runMsg{capture: capture, err: err}
}

// finish turns a completed run into the result screen, or an error back on the
// picker.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) finish(msg runMsg) (tea.Model, tea.Cmd) {
	m.running = false
	m.progress.reset()
	m.capture = msg.capture
	m.resultSource = m.target
	if msg.err != nil {
		if fieldErrs := termkit.FieldErrors(msg.err); len(fieldErrs) > 0 && m.form != nil {
			return m.reopenForm(fieldErrs)
		}
		// A failed run that still produced output (a partial table, a message,
		// or a raw payload) is shown with the error above it, so the user sees
		// what came back instead of only a toast. A run that produced nothing
		// keeps the toast.
		if !captureHasContent(msg.capture) {
			cmd := m.showPicker(toast{kind: toastError, text: msg.err.Error()})

			return m, cmd
		}
		m.resultErr = msg.err
		m.result = m.resultView(append([]string{"✗ " + msg.err.Error()}, msg.capture.Messages()...))
		m.screen = screenResult

		return m, nil
	}

	m.resultErr = nil
	if m.history != nil {
		m.recordRun()
	}
	m.result = m.resultView(msg.capture.Messages())
	m.screen = screenResult

	return m, nil
}

// captureHasContent reports whether a capture produced anything worth showing.
func captureHasContent(c *termkit.Capture) bool {
	if c == nil {
		return false
	}

	return len(c.Tables()) > 0 || len(c.Messages()) > 0 || c.Raw() != ""
}

// resultView builds the result screen for the current capture and messages.
func (m *Model) resultView(messages []string) *termkit.ResultView {
	v := termkit.NewResultView(termkit.Result{
		Breadcrumb: m.crumb,
		Messages:   messages,
		Tables:     m.capture.Tables(),
		Raw:        m.capture.Raw(),
	}, m.width, m.height)
	v.SetKeys(m.keys)
	v.SetTheme(m.colors)

	return v
}

// reopenForm shows the form again with the entered values kept, marking the
// fields the failed run blamed. huh cannot leave its completed state, so the
// form is rebuilt from those values; View renders the field errors.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) reopenForm(fieldErrs []termkit.FieldError) (tea.Model, tea.Cmd) {
	for _, fieldErr := range fieldErrs {
		m.form.SetError(fieldErr.Field, fieldErr.Err)
	}
	m.form.Reset()
	m.toast = toast{}
	m.screen = screenForm

	return m, m.form.Form.Init()
}

// lastRun is the most recently run command still in the picker. Only the path
// is remembered (never flag values, which may be secrets), so rerunning reopens
// the command's form rather than replaying its arguments.
func (m *Model) lastRun() (item, bool) {
	if m.history == nil {
		return item{}, false
	}
	recent := m.history.Recent()
	if len(recent) == 0 {
		return item{}, false
	}
	for _, it := range m.list.Items() {
		if picked, ok := it.(item); ok && picked.path == recent[0] {
			return picked, true
		}
	}

	return item{}, false
}

// recordRun tells the history about the finished command, under the path the
// picker shows for it.
func (m *Model) recordRun() {
	for _, it := range m.list.Items() {
		if picked, ok := it.(item); ok && picked.cmd == m.target {
			m.history.Record(picked.path)

			return
		}
	}
}

// View implements tea.Model.
func (m *Model) View() string {
	if m.help {
		return m.helpView()
	}

	switch m.screen {
	case screenForm:
		return m.form.View()
	case screenConfirm:
		yes, no := termkit.Label(m.keys.Yes), termkit.Label(m.keys.No)
		hint := yes + " confirm · " + no + " cancel"
		if termkit.IsNarrow(m.width) {
			hint = yes + " · " + no
		}
		return "\n  " + m.colors.WarningStyle().Render(fmt.Sprintf(m.prompt, m.crumb)) +
			"\n\n  " + m.colors.MutedStyle().Render(hint)
	case screenRunning:
		return m.runningView()
	case screenResult:
		return m.result.View()
	case screenTheme:
		return m.themeView()
	default:
		return m.pickerView()
	}
}

// prefillForm seeds the open form with the values remembered for the target.
func (m *Model) prefillForm() {
	if m.prefill == nil || m.form == nil {
		return
	}
	for field, value := range m.prefill.Values(pathBelow(m.root, m.target)) {
		m.form.SetValue(field, value)
	}
}

// recordPrefill remembers the open form's values for the target, so the next
// open starts from them. Secret fields are omitted by Form.Values.
func (m *Model) recordPrefill() {
	if m.prefill == nil || m.form == nil {
		return
	}
	command := pathBelow(m.root, m.target)
	for field, value := range m.form.Values() {
		m.prefill.SetValue(command, field, value)
	}
}

// themeNames is configured, or every built-in theme name sorted.
func themeNames(configured []string) []string {
	if len(configured) > 0 {
		return slices.Clone(configured)
	}
	names := make([]string, 0, len(termkit.Themes()))
	for name := range termkit.Themes() {
		names = append(names, name)
	}
	slices.Sort(names)

	return names
}

// storedTheme returns the theme store remembered, when it names an offered
// theme, and its name so the theme screen can mark it; "" when there is none.
func storedTheme(store ThemeStore, themes []string) (string, termkit.Theme) {
	if store == nil {
		return "", termkit.Theme{}
	}
	name := store.Theme()
	if !slices.Contains(themes, name) {
		return "", termkit.Theme{}
	}
	if theme, ok := termkit.ThemeFor(name); ok {
		return name, theme
	}

	return "", termkit.Theme{}
}

// themeView lists the offered palettes, marking the active one and the cursor.
func (m *Model) themeView() string {
	var b strings.Builder
	b.WriteString("\n  " + m.colors.TitleStyle().Render("theme") + "\n\n")
	for i, name := range m.themes {
		cursor := "  "
		if i == m.themeCursor {
			cursor = m.colors.AccentStyle().Render("› ")
		}
		mark := "  "
		if name == m.themeName {
			mark = m.colors.SuccessMark() + " "
		}
		b.WriteString("  " + cursor + mark + name + "\n")
	}
	b.WriteString("\n  " + m.colors.MutedStyle().Render(
		termkit.Label(m.keys.Open)+" apply · "+termkit.Label(m.keys.Close)+" back"))

	return b.String()
}

//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) updateTheme(press tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case termkit.Matches(m.keys.ListUp, press.String()):
		m.themeCursor = (m.themeCursor - 1 + len(m.themes)) % len(m.themes)
	case termkit.Matches(m.keys.ListDown, press.String()):
		m.themeCursor = (m.themeCursor + 1) % len(m.themes)
	case termkit.Matches(m.keys.Open, press.String()):
		return m, m.applyTheme(m.themes[m.themeCursor])
	case termkit.Matches(m.keys.Close, press.String()):
		m.screen = screenPicker
	}

	return m, nil
}

// applyTheme switches the session's theme to name, remembers it, refreshes the
// chrome whose styles were baked from the old theme, and returns to the picker
// with a toast.
func (m *Model) applyTheme(name string) tea.Cmd {
	theme, ok := termkit.ThemeFor(name)
	if !ok {
		m.screen = screenPicker

		return nil
	}
	m.colors = theme
	m.formOpts.Colors = theme
	m.themeName = name
	if m.theme != nil {
		m.theme.SetTheme(name)
	}
	m.refreshChrome()

	return m.showPicker(toast{kind: toastSuccess, text: "theme: " + name})
}

// refreshChrome re-bakes the styles a theme switch leaves stale: the picker's
// delegate and page indicator, and the progress bar.
func (m *Model) refreshChrome() {
	m.list.SetDelegate(newGroupDelegate(m.colors))
	tintPaginator(&m.list, m.colors)
	m.bar = newProgressBar(m.colors)
}

// runningView is the running screen: the spinner, the command line, and — when
// the command has reported progress — a progress bar with its label.
func (m *Model) runningView() string {
	line := "\n  " + m.spin.View() + "  " + m.colors.MutedStyle().Render(m.crumb)
	if bar := m.progressView(); bar != "" {
		line += "\n\n  " + bar
	}

	return line
}

// progressView renders the running command's reported progress, or "" when it
// has reported none (a non-positive total).
func (m *Model) progressView() string {
	done, total, label := m.progress.snapshot()
	if total <= 0 {
		return ""
	}

	percent := min(1, max(0, float64(done)/float64(total)))
	bar := m.bar.ViewAs(percent)
	if label != "" {
		bar += "  " + m.colors.MutedStyle().Render(label)
	}

	return bar
}

// newProgressBar builds the running screen's progress bar, filled with the
// theme's accent.
func newProgressBar(colors termkit.Theme) progress.Model {
	return progress.New(
		progress.WithSolidFill(termkit.AdaptiveHex(colors.Accent, termkit.HasDarkBackground())),
		progress.WithWidth(listWidth),
	)
}

// pickerView is the command list plus a footer showing the current toast, or
// the key hint when none is showing.
func (m *Model) pickerView() string {
	var b strings.Builder
	b.WriteString(m.list.View())

	if m.toast.text != "" {
		b.WriteString("\n" + m.toastView())
	} else {
		b.WriteString("\n" + m.colors.MutedStyle().Render(termkit.Label(m.keys.Help)+" for keys"))
	}

	return b.String()
}

// showPicker returns to the picker showing t as a transient toast, arming its
// expiry with a tick.
func (m *Model) showPicker(t toast) tea.Cmd {
	m.screen = screenPicker
	m.toastSeq++
	t.id = m.toastSeq
	m.toast = t

	return tea.Tick(toastTimeout(t.kind), func(time.Time) tea.Msg {
		return toastExpireMsg{id: t.id}
	})
}

// Report implements termkit.Progress.
func (p *runProgress) Report(done, total int, label string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.done, p.total, p.label = done, total, label
}

// snapshot reads the current progress.
func (p *runProgress) snapshot() (done, total int, label string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.done, p.total, p.label
}

// reset clears the progress before the next run.
func (p *runProgress) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.done, p.total, p.label = 0, 0, ""
}

// toastTimeout is how long a toast of kind stays visible.
func toastTimeout(kind toastKind) time.Duration {
	if kind == toastError {
		return toastErrorDuration
	}

	return toastDuration
}

// toastView renders the current toast with its outcome mark.
func (m *Model) toastView() string {
	if m.toast.kind == toastError {
		return m.colors.ErrorMark() + " " + m.colors.ErrorStyle().Render(m.toast.text)
	}

	return m.colors.SuccessMark() + " " + m.colors.MutedStyle().Render(m.toast.text)
}

// helpView renders the `?` overlay: the consumer's Help Markdown (if any)
// above a table of the session's keys, read from the key map so a rebinding
// shows up here. The whole document is rendered by termkit/markdown, so it
// tracks the active theme.
func (m *Model) helpView() string {
	body := markdown.Render(m.helpMarkdown(), m.width, m.colors)

	return body + "\n\n" + m.colors.MutedStyle().Render("press any key to close")
}

// helpMarkdown builds the overlay's Markdown source: the consumer's Help text
// followed by a key table.
func (m *Model) helpMarkdown() string {
	var b strings.Builder
	if text := strings.TrimSpace(m.helpText); text != "" {
		b.WriteString(text)
		b.WriteString("\n\n")
	}

	b.WriteString("## keys\n\n")
	b.WriteString("| key | action |\n| --- | --- |\n")
	for _, binding := range m.helpBindings() {
		fmt.Fprintf(&b, "| `%s` | %s |\n", termkit.BindingKeys(binding), tableCell(binding.Help().Desc))
	}

	return b.String()
}

// helpBindings is the keys the overlay documents, in order.
func (m *Model) helpBindings() []key.Binding {
	return []key.Binding{
		m.keys.ListUp,
		m.keys.ListDown,
		m.keys.ListPageUp,
		m.keys.ListPageDown,
		m.keys.ListTop,
		m.keys.ListBottom,
		m.keys.Filter,
		m.keys.Open,
		m.keys.Rerun,
		m.keys.Theme,
		m.keys.NextField,
		m.keys.Toggle,
		m.keys.Cancel,
		m.keys.Help,
		m.keys.PickerQuit,
		m.keys.Quit,
	}
}

// tableCell escapes a Markdown table cell.
func tableCell(text string) string {
	return strings.ReplaceAll(text, "|", "\\|")
}
