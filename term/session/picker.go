package session

import (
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

// pickerView is the command list plus a footer showing the current toast, or
// the key hint when none is showing.
func (m *Model) pickerView() string {
	var b strings.Builder
	b.WriteString(m.list.View())

	if m.toast.text != "" {
		b.WriteString("\n" + m.toastView())
	} else {
		b.WriteString("\n" + m.colors.MutedStyle().Render(term.Label(m.keys.Help)+" for keys"))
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
