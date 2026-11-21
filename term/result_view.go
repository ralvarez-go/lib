package term

import (
	"fmt"
	"strings"
)

// View implements tea.Model.
func (v *ResultView) View() string {
	var b strings.Builder
	b.WriteString(v.theme.TitleStyle().Render(v.breadcrumb))
	b.WriteByte('\n')

	for _, msg := range v.messages {
		b.WriteString(v.theme.MutedStyle().Render(msg))
		b.WriteByte('\n')
	}

	switch {
	case v.hasPages():
		if len(v.pages) > 1 {
			b.WriteString(v.tabLine())
			b.WriteByte('\n')
		}
		b.WriteString(v.pageView())
		b.WriteByte('\n')
	case v.hasRaw:
		b.WriteString(v.raw.View())
		b.WriteByte('\n')
	case len(v.messages) == 0:
		b.WriteString(v.theme.MutedStyle().Render(resultEmpty))
		b.WriteByte('\n')
	}

	if v.filtering {
		b.WriteString(v.input.View())
		b.WriteByte('\n')
	}

	b.WriteString(v.theme.MutedStyle().Render(v.help()))
	return b.String()
}

// pageView renders the active page: a table's own View, or a panel rendered
// at the current content size.
func (v *ResultView) pageView() string {
	page := v.activePage()
	if page.isTable() {
		return page.table.View()
	}
	return page.panel.View(v.width, v.contentHeight(v.height, len(v.pages) > 1))
}

// tabLine renders the active page's position — "Title (2/3)" when it has a
// title, "Table 2/3" for an untitled table, "Panel 2/3" for an untitled panel
// — so it's clear more than one page is present.
func (v *ResultView) tabLine() string {
	page := v.activePage()
	i, n := v.active+1, len(v.pages)

	label := fmt.Sprintf("Table %d/%d", i, n)
	switch {
	case page.title != "":
		label = fmt.Sprintf("%s (%d/%d)", page.title, i, n)
	case !page.isTable():
		label = fmt.Sprintf("Panel %d/%d", i, n)
	}
	return v.theme.AccentStyle().Render(label)
}

// help returns the key-hint line: the scroll hint, a Tab hint when there is
// more than one page, the active table's RowActions, and the escape hint.
func (v *ResultView) help() string {
	if v.filtering {
		return "(enter apply · esc clear)"
	}

	page := v.activePage()
	narrow := IsNarrow(v.width)
	parts := []string{"↑/↓ scroll"}
	if narrow {
		parts[0] = "↑/↓"
	}

	// add appends key + description, or the bare key on a narrow terminal.
	add := func(key, desc string) {
		if narrow {
			parts = append(parts, key)
			return
		}
		parts = append(parts, key+" "+desc)
	}

	if len(v.pages) > 1 {
		add(Label(v.keys.NextPage), "next page")
	}
	if v.hasPages() && page.isTable() {
		add(Label(v.keys.Filter), "filter")
		add(Label(v.keys.Sort), page.sortLabel())
		if page.query != "" {
			parts = append(parts, "filter: "+page.query)
		}
		for _, a := range page.actions {
			add(a.Key, a.Label)
		}
	}
	add(Label(v.keys.Close), "back to the menu")

	return "(" + strings.Join(parts, " · ") + ")"
}

// contentHeight is the total height a table or panel may occupy. tabLine
// takes an extra row when there is more than one page.
func (v *ResultView) contentHeight(height int, tabLine bool) int {
	rows := resultChromeRows + len(v.messages)
	if tabLine {
		rows++
	}
	return max(1, height-rows)
}

// resize stores the new terminal size and updates every table's (or the raw
// viewport's) size, so switching pages after a resize doesn't show a stale
// size. Panels get the new size when they render, so they need no stored
// state.
func (v *ResultView) resize(width, height int) {
	v.width, v.height = width, height
	v.input.Width = max(1, width-2)
	multi := len(v.pages) > 1
	switch {
	case v.hasPages():
		h := v.contentHeight(height, multi)
		for i := range v.pages {
			if v.pages[i].isTable() {
				v.pages[i].table.SetWidth(width)
				v.pages[i].table.SetHeight(h)
			}
		}
	case v.hasRaw:
		v.raw.Width = width
		v.raw.Height = v.contentHeight(height, false)
	}
}
