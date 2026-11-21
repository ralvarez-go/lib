package session

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"

	"go.ralva.dev/lib/term"
	"go.ralva.dev/lib/term/markdown"
)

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
