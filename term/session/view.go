package session

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"

	"go.ralva.dev/lib/term"
	termformat "go.ralva.dev/lib/term/format"
	"go.ralva.dev/lib/term/markdown"
)

// View implements tea.Model.
func (m *Model) View() string {
	if m.help {
		return m.helpView()
	}

	switch m.screen {
	case screenForm:
		return m.form.View()
	case screenConfirm:
		yes, no := term.Label(m.keys.Yes), term.Label(m.keys.No)
		hint := yes + " confirm · " + no + " cancel"
		if termformat.IsNarrow(m.width) {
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

// runningView is the running screen: the spinner, the command line, and — when
// the command has reported progress — a progress bar with its label.
func (m *Model) runningView() string {
	line := "\n  " + m.spin.View() + "  " + m.colors.MutedStyle().Render(m.crumb)
	if bar := m.progressView(); bar != "" {
		line += "\n\n  " + bar
	}

	return line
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
// shows up here. The whole document is rendered by term/markdown, so it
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
		fmt.Fprintf(&b, "| `%s` | %s |\n", term.BindingKeys(binding), tableCell(binding.Help().Desc))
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
