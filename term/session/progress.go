package session

import (
	"github.com/charmbracelet/bubbles/progress"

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
