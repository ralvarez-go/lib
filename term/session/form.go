package session

import (
	tea "github.com/charmbracelet/bubbletea"

	"go.ralva.dev/lib/term"
)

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
