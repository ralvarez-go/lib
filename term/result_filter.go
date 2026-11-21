package term

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// startFilter focuses the filter input, seeded with the page's current query.
func (v *ResultView) startFilter() tea.Cmd {
	v.filtering = true
	v.input.SetValue(v.pages[v.active].query)
	v.input.CursorEnd()

	return v.input.Focus()
}

// clearFilter drops the active page's query and restores all of its rows.
func (v *ResultView) clearFilter() {
	page := &v.pages[v.active]
	page.query = ""
	v.input.SetValue("")
	v.refresh(page)
}

// updateFilter handles keys while the filter input is focused: enter applies
// (leaving the input open with the query kept), esc clears it, and every other
// key edits the query, narrowing the table as it types. Only esc clears, so a
// query may contain letters that other screens bind (q, s).
//
//nolint:ireturn // required by the tea.Model interface this method hands into
func (v *ResultView) updateFilter(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch pressed := key.String(); pressed {
	case "enter":
		v.filtering = false

		return v, nil
	case "esc":
		v.clearFilter()
		v.filtering = false

		return v, nil
	}

	page := &v.pages[v.active]
	var cmd tea.Cmd
	v.input, cmd = v.input.Update(key)
	page.query = v.input.Value()
	v.refresh(page)

	return v, cmd
}

// filterRows keeps the rows with a cell containing query (case-insensitive),
// alongside their IDs when ids is aligned with rows.
func filterRows(rows [][]any, ids []string, query string) (kept [][]any, keptIDs []string) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return rows, ids
	}

	kept = make([][]any, 0, len(rows))
	if ids != nil {
		keptIDs = make([]string, 0, len(rows))
	}
	for i, row := range rows {
		if !rowMatches(row, q) {
			continue
		}
		kept = append(kept, row)
		if keptIDs != nil {
			keptIDs = append(keptIDs, ids[i])
		}
	}

	return kept, keptIDs
}

// rowMatches reports whether any cell contains the lower-cased query.
func rowMatches(row []any, lowerQuery string) bool {
	for _, cell := range row {
		if strings.Contains(strings.ToLower(StripANSI(fmt.Sprint(cell))), lowerQuery) {
			return true
		}
	}

	return false
}
