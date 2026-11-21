package session

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"go.ralva.dev/lib/term"
)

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
