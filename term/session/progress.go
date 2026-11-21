package session

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"

	"go.ralva.dev/lib/term"
	termformat "go.ralva.dev/lib/term/format"
)

// progressView renders the running command's reported progress, or "" when it
// has reported none (a non-positive total).
func (m *Model) progressView() string {
	done, total, label := m.progress.snapshot()
	if total <= 0 {
		return ""
	}

	percent := min(1, max(0, float64(done)/float64(total)))
	bar := m.bar.ViewAs(percent)
	if label != "" {
		bar += "  " + m.colors.MutedStyle().Render(label)
	}

	return bar
}

// newProgressBar builds the running screen's progress bar, filled with the
// theme's accent.
func newProgressBar(colors termformat.Theme) progress.Model {
	return progress.New(
		progress.WithSolidFill(termformat.AdaptiveHex(colors.Accent, termformat.HasDarkBackground())),
		progress.WithWidth(listWidth),
	)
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

// Report implements term.Progress.
func (p *runProgress) Report(done, total int, label string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.done, p.total, p.label = done, total, label
}

// snapshot reads the current progress.
func (p *runProgress) snapshot() (done, total int, label string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.done, p.total, p.label
}

// reset clears the progress before the next run.
func (p *runProgress) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.done, p.total, p.label = 0, 0, ""
}
