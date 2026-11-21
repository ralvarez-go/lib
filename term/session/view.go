package session

import (
	"fmt"
	"time"

	"go.ralva.dev/lib/term"
	termformat "go.ralva.dev/lib/term/format"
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
