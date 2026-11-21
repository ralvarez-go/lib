package session

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"go.ralva.dev/lib/term"
	termformat "go.ralva.dev/lib/term/format"
)

// themeNames is configured, or every built-in theme name sorted.
func themeNames(configured []string) []string {
	if len(configured) > 0 {
		return slices.Clone(configured)
	}
	names := make([]string, 0, len(termformat.Themes()))
	for name := range termformat.Themes() {
		names = append(names, name)
	}
	slices.Sort(names)

	return names
}

// storedTheme returns the theme store remembered, when it names an offered
// theme, and its name so the theme screen can mark it; "" when there is none.
func storedTheme(store ThemeStore, themes []string) (themeName string, theme termformat.Theme) {
	if store == nil {
		return "", termformat.Theme{}
	}
	themeName = store.Theme()
	if !slices.Contains(themes, themeName) {
		return "", termformat.Theme{}
	}
	if found, ok := termformat.ThemeFor(themeName); ok {
		return themeName, found
	}

	return "", termformat.Theme{}
}

// themeView lists the offered palettes, marking the active one and the cursor.
func (m *Model) themeView() string {
	var b strings.Builder
	b.WriteString("\n  " + m.colors.TitleStyle().Render("theme") + "\n\n")
	for i, name := range m.themes {
		cursor := "  "
		if i == m.themeCursor {
			cursor = m.colors.AccentStyle().Render("› ")
		}
		mark := "  "
		if name == m.themeName {
			mark = m.colors.SuccessMark() + " "
		}
		b.WriteString("  " + cursor + mark + name + "\n")
	}
	b.WriteString("\n  " + m.colors.MutedStyle().Render(
		term.Label(m.keys.Open)+" apply · "+term.Label(m.keys.Close)+" back"))

	return b.String()
}

//nolint:ireturn // required by the tea.Model interface this method implements
func (m *Model) updateTheme(press tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case term.Matches(m.keys.ListUp, press.String()):
		m.themeCursor = (m.themeCursor - 1 + len(m.themes)) % len(m.themes)
	case term.Matches(m.keys.ListDown, press.String()):
		m.themeCursor = (m.themeCursor + 1) % len(m.themes)
	case term.Matches(m.keys.Open, press.String()):
		cmd := m.applyTheme(m.themes[m.themeCursor])

		return m, cmd
	case term.Matches(m.keys.Close, press.String()):
		m.screen = screenPicker
	}

	return m, nil
}

// applyTheme switches the session's theme to name, remembers it, refreshes the
// chrome whose styles were baked from the old theme, and returns to the picker
// with a toast.
func (m *Model) applyTheme(name string) tea.Cmd {
	theme, ok := termformat.ThemeFor(name)
	if !ok {
		m.screen = screenPicker

		return nil
	}
	m.colors = theme
	m.formOpts.Colors = theme
	m.themeName = name
	if m.theme != nil {
		m.theme.SetTheme(name)
	}
	m.refreshChrome()

	return m.showPicker(toast{kind: toastSuccess, text: "theme: " + name})
}

// refreshChrome re-bakes the styles a theme switch leaves stale: the picker's
// delegate and page indicator, and the progress bar.
func (m *Model) refreshChrome() {
	m.list.SetDelegate(newGroupDelegate(m.colors))
	tintPaginator(&m.list, m.colors)
	m.bar = newProgressBar(m.colors)
}
