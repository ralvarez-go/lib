// Package session is the shared interactive shell for term CLIs: it lists a
// cobra command tree, collects a selected command's flags with term/form +
// huh, runs it in-process under a term.Capture, and pages the captured
// tables and charts with term.ResultView.
//
// It exists so devtrack, rsk, and the finance CLI stop rebuilding the same
// picker → form → result screens (and the chrome around them) per repo; a
// consumer supplies only its command tree and how to run a command captured.
package session

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"go.ralva.dev/lib/term"
	"go.ralva.dev/lib/term/form"
	termformat "go.ralva.dev/lib/term/format"
	"go.ralva.dev/lib/term/huh"
)

type (
	// RunFunc runs one command in-process under the consumer's capture wiring
	// and returns what it captured. ctx is the session's base context (set by
	// Run), so canceling it cancels an in-flight command. Consumers adapt their
	// own output layer to a term.Capture (see the finance CLI's reporter, or
	// devtrack's output.WithCapture).
	RunFunc func(ctx context.Context, target *cobra.Command, argv []string) (*term.Capture, error)

	// RowActionEvent is what a fired row action carries into a RowAction
	// resolver: the source command whose result is showing, the full argv that
	// run used (program name first, so a resolver can carry a scope flag such
	// as --global over), the captured page the action fired on (its Title
	// often carries the scope), the selected row's Data.IDs entry (empty when
	// the table set none), and the pressed term.RowAction.Key.
	RowActionEvent struct {
		Source     *cobra.Command
		Table      term.Data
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
		History       History
		Theme         ThemeStore
		Prefill       Prefill
		Keys          *term.KeyMap
		Root          *cobra.Command
		Run           RunFunc
		Runnable      func(*cobra.Command) bool
		RowAction     RowAction
		Colors        termformat.Theme
		Title         string
		ConfirmPrompt string
		PickerTitle   string
		Help          string
		Fields        form.Options
		Themes        []string
		Form          huh.Options
		ListWidth     int
		ListHeight    int
		MaxRecent     int
		DisableMouse  bool
		Accessible    bool
	}

	// History remembers which commands a user ran, so the picker can float
	// them up. The session does no file I/O itself; a consumer persists it
	// (term/history is an optional JSON file store).
	History interface {
		// Recent returns command paths (as shown in the picker), most recent
		// first.
		Recent() []string
		// Record notes that the command at path was just run.
		Record(path string)
	}

	// Prefill remembers a command's field values between runs, so the form
	// seeds from the last entry. The session does no I/O; a consumer persists
	// it (term/prefs is an optional file store).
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
	groupDelegate struct { //nolint:govet // fieldalignment wants colors first (8 bytes), but embeddedstructfieldcheck requires the embedded field first
		list.DefaultDelegate

		colors termformat.Theme
	}

	// runProgress is the Progress the session hands a running command. The
	// command may report from any goroutine, so every field is read and written
	// under the mutex (the UI renders from the event loop).
	runProgress struct {
		label string
		done  int
		total int
		mu    sync.Mutex
	}

	// screen is which of the session's screens is showing.
	screen int

	// runMsg reports a finished captured run back to the session.
	runMsg struct {
		capture *term.Capture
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
		list         list.Model
		fieldOpts    form.Options
		prefill      Prefill
		history      History
		resultErr    error
		theme        ThemeStore
		root         *cobra.Command
		rowAction    RowAction
		run          RunFunc
		target       *cobra.Command
		capture      *term.Capture
		result       *term.ResultView
		resultSource *cobra.Command
		form         *huh.Form
		formOpts     huh.Options
		colors       termformat.Theme
		progress     runProgress
		prompt       string
		title        string
		crumb        string
		helpText     string
		themeName    string
		keys         term.KeyMap
		rowArgv      []string
		lastArgv     []string
		themes       []string
		spin         spinner.Model
		toast        toast
		bar          progress.Model
		width        int
		themeCursor  int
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
	m.run = func(_ context.Context, target *cobra.Command, argv []string) (*term.Capture, error) {
		return inner(term.WithProgress(ctx, &m.progress), target, argv)
	}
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
		m.list.SetShowHelp(!termformat.IsNarrow(typed.Width))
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
	case term.RowActionMsg:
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
