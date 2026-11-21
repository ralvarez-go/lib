package session

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"go.ralva.dev/lib/term"
)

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
