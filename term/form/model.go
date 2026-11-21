package form

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"go.ralva.dev/lib/term"
	"go.ralva.dev/lib/term/datepicker"
	termformat "go.ralva.dev/lib/term/format"
)

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	return textinput.Blink
}

// Update implements tea.Model.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = size.Width, size.Height
		width := max(size.Width-widthMargin, minInputWidth)
		for _, field := range m.fields {
			field.input.Width = width
		}

		return m, nil
	}

	if key, ok := msg.(tea.KeyMsg); ok && m.handleKey(key) {
		return m, nil
	}
	if m.confirm || len(m.fields) == 0 {
		return m, nil
	}

	var cmd tea.Cmd
	m.fields[m.index].input, cmd = m.fields[m.index].input.Update(msg)

	return m, cmd
}

// SetKeys replaces the form's key bindings (the default is
// term.DefaultKeyMap).
func (m *Model) SetKeys(keys term.KeyMap) { m.keys = keys }

// SetTheme replaces the theme the form renders with (default TokyoNight).
func (m *Model) SetTheme(theme termformat.Theme) { m.theme = theme.OrDefault() }

// handleKey processes navigation, toggles, and submission, reporting whether it
// consumed the key.
func (m *Model) handleKey(key tea.KeyMsg) bool {
	pressed := key.String()
	switch {
	case term.Matches(m.keys.Cancel, pressed):
		m.canceled = true

		return true
	case term.Matches(m.keys.NextField, pressed):
		m.focusTo(m.index + 1)

		return true
	case term.Matches(m.keys.PrevField, pressed):
		m.focusTo(m.index - 1)

		return true
	case term.Matches(m.keys.Submit, pressed):
		m.enter()

		return true
	}

	if len(m.fields) == 0 || m.confirm {
		return true
	}
	field := m.fields[m.index]
	toggle := term.Matches(m.keys.Toggle, pressed)
	prev := term.Matches(m.keys.PrevOption, pressed)
	next := term.Matches(m.keys.NextOption, pressed)

	if field.Kind == KindBool && (toggle || prev || next) {
		field.boolVal = !field.boolVal

		return true
	}

	if field.Kind == KindEnum {
		switch {
		case toggle || prev:
			field.input.SetValue(cycle(field.Options, field.Value(), -1))

			return true
		case next:
			field.input.SetValue(cycle(field.Options, field.Value(), 1))

			return true
		}
	}

	// bool/enum fields have no free-text input: swallow everything else.
	return field.Kind == KindBool || field.Kind == KindEnum
}

// cycle moves value one step through options, wrapping.
func cycle(options []string, value string, delta int) string {
	if len(options) == 0 {
		return value
	}

	index := slices.Index(options, value)
	if index < 0 {
		index = 0
	} else {
		index = (index + delta + len(options)) % len(options)
	}

	return options[index]
}

// enter advances, validates on the last field, and submits from the
// confirmation.
func (m *Model) enter() {
	if len(m.fields) == 0 {
		m.submitted = true

		return
	}

	switch {
	case m.confirm:
		m.submitted = true
	case m.index < len(m.fields)-1:
		m.focusTo(m.index + 1)
	default:
		if err := m.Validate(); err != nil {
			m.err = err.Error()

			return
		}
		m.err = ""
		m.confirm = true
	}
}

// focusTo moves focus to index (wrapping) and blurs the rest. It is a no-op
// when there are no fields, so navigation cannot divide by zero.
func (m *Model) focusTo(index int) {
	count := len(m.fields)
	if count == 0 {
		return
	}
	m.index = (index%count + count) % count
	m.confirm = false
	m.focus()
}

func (m *Model) focus() {
	if len(m.fields) == 0 {
		return
	}

	for i, field := range m.fields {
		if i == m.index {
			field.input.Focus()
		} else {
			field.input.Blur()
		}
	}
}

// Validate checks every field, resolving dates and parsing numerics so problems
// surface in the form rather than after it runs.
func (m *Model) Validate() error {
	for _, field := range m.fields {
		if err := field.validate(m.now); err != nil {
			return err
		}
	}

	return nil
}

// Argv resolves the form to an argument list below prefix: only fields whose
// value differs from their default, with dates normalized to YYYY-MM-DD.
func (m *Model) Argv(prefix []string) []string {
	argv := append([]string{}, prefix...)
	var positional []string
	for _, field := range m.fields {
		if field.Positional {
			positional = append(positional, field.PositionalValues(field.Value())...)

			continue
		}
		argv = field.appendArgv(argv, m.now)
	}

	return AppendPositionals(argv, positional)
}

// View implements tea.Model: a title, then one aligned row per field
// (cursor + label, a value widget, and a dim usage hint).
func (m *Model) View() string {
	var b strings.Builder
	b.WriteString(m.theme.TitleStyle().Render(m.title))
	b.WriteByte('\n')

	if m.subtitle != "" {
		b.WriteString(m.theme.MutedStyle().Render(m.subtitle))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')

	width := m.labelWidth()
	for i, field := range m.fields {
		b.WriteString(m.fieldView(i, field, width))
	}

	if m.err != "" {
		b.WriteString("\n" + m.theme.ErrorStyle().Render("✗ "+m.err))
	}

	b.WriteByte('\n')
	if m.confirm {
		hint := "enter: run · esc: back"
		if termformat.IsNarrow(m.width) {
			hint = "enter · esc"
		}
		b.WriteString(m.theme.MutedStyle().Render("will run: " + strings.Join(m.Argv(nil), " ")))
		b.WriteByte('\n')
		b.WriteString(m.theme.MutedStyle().Render(hint))
	} else {
		hint := "tab next · space toggle/cycle · enter confirm · esc back"
		if termformat.IsNarrow(m.width) {
			hint = "tab · space · enter · esc"
		}
		b.WriteString(m.theme.MutedStyle().Render(hint))
	}

	return b.String()
}

// labelWidth is the widest label, so every value starts in the same column.
func (m *Model) labelWidth() int {
	width := 0
	for _, field := range m.fields {
		if w := lipgloss.Width(field.displayLabel()); w > width {
			width = w
		}
	}

	return width
}

// displayLabel is a field's label plus the required marker.
func (f *Field) displayLabel() string {
	if f.Required {
		return f.Label + " *"
	}

	return f.Label
}

// fieldView renders one aligned row: cursor + label, the value widget, and the
// usage hint.
func (m *Model) fieldView(i int, field *Field, labelWidth int) string {
	cursor := "  "
	label := field.displayLabel()
	if i == m.index && !m.confirm {
		cursor = m.theme.AccentStyle().Render("› ")
		label = m.theme.AccentStyle().Render(label)
	} else {
		label = m.theme.MutedStyle().Render(label)
	}

	pad := strings.Repeat(" ", max(0, labelWidth-lipgloss.Width(field.displayLabel())))

	return fmt.Sprintf("%s%s%s   %s%s\n", cursor, label, pad, m.valueView(field), m.hint(field))
}

// valueView renders a field's widget: a checkbox, an option selector, a date
// (with its resolved value), or the text input.
func (m *Model) valueView(field *Field) string {
	switch field.Kind {
	case KindBool:
		if field.boolVal {
			return m.theme.SuccessStyle().Render("[x]")
		}

		return m.theme.MutedStyle().Render("[ ]")
	case KindEnum:
		return m.theme.MutedStyle().Render("‹") + " " +
			m.theme.AccentStyle().Render(field.Value()) + " " +
			m.theme.MutedStyle().Render("›")
	case KindDate:
		out := field.input.View()
		if resolved := m.resolvedDate(field.Value()); resolved != "" {
			out += " " + m.theme.MutedStyle().Render("→ "+resolved)
		}

		return out
	default:
		return field.input.View()
	}
}

// hint is the dim usage text shown after a field's value.
func (m *Model) hint(field *Field) string {
	if field.Help == "" || field.Help == field.Label || termformat.IsNarrow(m.width) {
		return ""
	}

	return "   " + m.theme.MutedStyle().Render(truncate(field.Help, formHintWidth))
}

// truncate shortens s to at most n runes, adding an ellipsis.
func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}

	return string(runes[:n-1]) + "…"
}

// resolvedDate formats a date field's current value, or "" when it can't be
// parsed yet (the field is mid-typing).
func (m *Model) resolvedDate(value string) string {
	if value == "" {
		return ""
	}
	t, err := datepicker.ParseAny(value, m.now)
	if err != nil {
		return ""
	}

	return t.Format(datepicker.Layout)
}

// Submitted reports whether the form was confirmed.
func (m *Model) Submitted() bool { return m.submitted }

// Canceled reports whether the form was abandoned.
func (m *Model) Canceled() bool { return m.canceled }

// Err returns the last validation error, or "".
func (m *Model) Err() string { return m.err }
