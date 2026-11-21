package session

import (
	tea "github.com/charmbracelet/bubbletea"

	"go.ralva.dev/lib/term"
)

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

// captureHasContent reports whether a capture produced anything worth showing.
func captureHasContent(c *term.Capture) bool {
	if c == nil {
		return false
	}

	return len(c.Tables()) > 0 || len(c.Messages()) > 0 || c.Raw() != ""
}
