package session

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"go.ralva.dev/lib/term"
	"go.ralva.dev/lib/term/huh"
)

//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) handleKey(press tea.KeyMsg) (tea.Model, tea.Cmd) {
	if term.Matches(m.keys.Quit, press.String()) {
		return m, tea.Quit
	}
	if term.Matches(m.keys.Help, press.String()) && m.screen == screenPicker {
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
	if term.Matches(m.keys.PickerQuit, press.String()) && m.list.FilterState() != list.Filtering {
		return m, tea.Quit
	}
	if term.Matches(m.keys.Rerun, press.String()) && m.list.FilterState() != list.Filtering {
		if last, ok := m.lastRun(); ok {
			return m.start(last.cmd)
		}

		return m, nil
	}
	if term.Matches(m.keys.Open, press.String()) && m.list.FilterState() != list.Filtering {
		if selected, ok := m.list.SelectedItem().(item); ok {
			return m.start(selected.cmd)
		}

		return m, nil
	}
	if term.Matches(m.keys.Theme, press.String()) && m.list.FilterState() != list.Filtering && len(m.themes) > 0 {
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

	m.form = huh.NewWith(fields, time.Now(), m.formOpts)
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
func (m *Model) handleRowAction(msg term.RowActionMsg) (tea.Model, tea.Cmd) {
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
	if term.IsDestructive(m.target) && !slices.ContainsFunc(m.argv(), isYesFlag) {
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
	case term.Matches(m.keys.Yes, pressed):
		cmd := m.execute()

		return m, cmd
	case term.Matches(m.keys.No, pressed):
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
	ctx := term.WithProgress(context.Background(), &m.progress)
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
		if fieldErrs := term.FieldErrors(msg.err); len(fieldErrs) > 0 && m.form != nil {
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
func captureHasContent(c *term.Capture) bool {
	if c == nil {
		return false
	}

	return len(c.Tables()) > 0 || len(c.Messages()) > 0 || c.Raw() != ""
}

// resultView builds the result screen for the current capture and messages.
func (m *Model) resultView(messages []string) *term.ResultView {
	v := term.NewResultView(term.Result{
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
func (m *Model) reopenForm(fieldErrs []term.FieldError) (tea.Model, tea.Cmd) {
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
