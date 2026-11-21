package session

import (
	tea "github.com/charmbracelet/bubbletea"

	"go.ralva.dev/lib/term"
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
