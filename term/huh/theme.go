package huh

import (
	"github.com/charmbracelet/huh"

	termformat "go.ralva.dev/lib/term/format"
)

// Theme builds a huh theme from a term theme (zero: TokyoNight), so forms
// match the tables and charts.
func Theme(colors termformat.Theme) *huh.Theme {
	colors = colors.OrDefault()
	t := huh.ThemeBase()

	accent := colors.Accent
	muted := colors.Muted
	danger := colors.Danger

	for _, styles := range []*huh.FieldStyles{&t.Focused, &t.Blurred} {
		styles.Description = styles.Description.Foreground(muted)
		styles.ErrorIndicator = styles.ErrorIndicator.Foreground(danger)
		styles.ErrorMessage = styles.ErrorMessage.Foreground(danger)
	}

	t.Focused.Title = t.Focused.Title.Foreground(accent).Bold(true)
	t.Focused.NoteTitle = t.Focused.NoteTitle.Foreground(accent).Bold(true)
	t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(accent)
	t.Focused.SelectedOption = t.Focused.SelectedOption.Foreground(accent)
	t.Focused.SelectedPrefix = t.Focused.SelectedPrefix.Foreground(accent)
	t.Focused.FocusedButton = t.Focused.FocusedButton.Background(accent)
	t.Focused.TextInput.Cursor = t.Focused.TextInput.Cursor.Foreground(accent)
	t.Focused.TextInput.Prompt = t.Focused.TextInput.Prompt.Foreground(accent)
	t.Blurred.Title = t.Blurred.Title.Foreground(muted)

	return t
}
