package term

import (
	tea "github.com/charmbracelet/bubbletea"
)

// handleKey applies ResultView's own keybindings: close, page switch, and the
// active page's RowActions (tables only). handled is false when the key is
// none of those, so Update forwards it to the active table or viewport
// instead.
func (v *ResultView) handleKey(key string) (cmd tea.Cmd, handled bool) {
	switch {
	case Matches(v.keys.Close, key):
		v.closed = true
		return nil, true
	case Matches(v.keys.NextPage, key):
		if len(v.pages) > 1 {
			v.active = (v.active + 1) % len(v.pages)
		}
		return nil, true
	case Matches(v.keys.PrevPage, key):
		if len(v.pages) > 1 {
			v.active = (v.active - 1 + len(v.pages)) % len(v.pages)
		}
		return nil, true
	case Matches(v.keys.Sort, key):
		if page := v.activePage(); page.isTable() {
			v.cycleSort()
			return nil, true
		}
	case Matches(v.keys.Filter, key):
		if page := v.activePage(); page.isTable() {
			return v.startFilter(), true
		}
	}

	if v.hasPages() {
		if action, ok := v.matchAction(key); ok {
			return func() tea.Msg { return action }, true
		}
	}
	return nil, false
}

// matchAction reports the RowActionMsg for key on the active page, when key
// matches one of its RowActions (tables only); ID is taken from the row
// currently under the cursor, or left empty when the table set no IDs or the
// cursor is out of range.
func (v *ResultView) matchAction(key string) (RowActionMsg, bool) {
	page := v.activePage()
	if !page.isTable() {
		return RowActionMsg{}, false
	}
	for _, a := range page.actions {
		if a.Key != key {
			continue
		}
		row := page.table.Cursor()
		var id string
		if row < len(page.viewIDs) {
			id = page.viewIDs[row]
		}
		return RowActionMsg{Table: v.active, Row: row, ID: id, Key: a.Key}, true
	}
	return RowActionMsg{}, false
}
