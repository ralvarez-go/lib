package huhform

import (
	"github.com/charmbracelet/huh"

	"github.com/ralvarezdev/termkit"
)

// Theme builds a huh theme from termkit's live palette, so forms match the
// tables and charts. It reads the palette at call time; New applies it, so a
// palette switched before the form is built is honored.
func Theme() *huh.Theme {
	t := huh.ThemeBase()

	accent := termkit.ColorAccent
	muted := termkit.ColorMuted
	danger := termkit.ColorDanger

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
