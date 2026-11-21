package term

import (
	"slices"
)

// cycleSort advances the active table's sort: none -> column 0 ascending ->
// column 0 descending -> column 1 ascending -> ... -> none, rebuilding the
// table each time. Panels and raw results are left alone.
func (v *ResultView) cycleSort() {
	page := &v.pages[v.active]
	switch {
	case page.sortCol < 0:
		page.sortCol, page.sortDesc = 0, false
	case !page.sortDesc:
		page.sortDesc = true
	default:
		page.sortCol++
		page.sortDesc = false
		if page.sortCol >= len(page.headers) {
			page.sortCol = -1
		}
	}
	v.refresh(page)
}

// refresh rebuilds page's table from its stored rows: the filter narrows them,
// then the sort orders them, keeping row IDs aligned. The sorted column is
// re-titled with an arrow.
func (v *ResultView) refresh(page *resultPage) {
	rows, ids := page.rows, page.ids
	if len(ids) != len(rows) {
		ids = nil
	}
	rows, ids = filterRows(rows, ids, page.query)
	if page.sortCol >= 0 && page.sortCol < len(page.headers) {
		order := sortOrder(page.headers, rows, page.sortCol, page.sortDesc)
		rows = permuteRows(rows, order)
		if ids != nil {
			ids = permuteStrings(ids, order)
		}
	}
	page.table.SetRows(buildRows(rows))
	page.table.SetColumns(buildColumns(page.titledData(), v.width))
	page.viewIDs = ids
}

// titledData is the page's headers with a sort arrow on the sorted column, so
// recomputing column widths accounts for it.
func (p resultPage) titledData() Data {
	headers := p.headers
	if p.sortCol >= 0 && p.sortCol < len(headers) {
		headers = slices.Clone(headers)
		headers[p.sortCol] += " " + p.sortArrow()
	}
	return Data{Headers: headers, Rows: p.rows}
}

// sortArrow is the direction indicator for the page's current sort.
func (p resultPage) sortArrow() string {
	if p.sortDesc {
		return "↓"
	}
	return "↑"
}

// sortLabel describes the page's current sort for the help line.
func (p resultPage) sortLabel() string {
	if p.sortCol < 0 || p.sortCol >= len(p.headers) {
		return "sort"
	}
	return "sort " + p.headers[p.sortCol] + " " + p.sortArrow()
}

// sortOrder returns the row indices ordered under (column col, direction desc),
// stably, so equal cells keep their original order.
func sortOrder(headers []string, rows [][]any, col int, desc bool) []int {
	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}
	if col < 0 || col >= len(headers) {
		return order
	}
	slices.SortStableFunc(order, func(a, b int) int {
		c := compareCells(cellKey(rows[a], col), cellKey(rows[b], col))
		if desc {
			return -c
		}
		return c
	})
	return order
}

// permuteRows reorders rows by order.
func permuteRows(rows [][]any, order []int) [][]any {
	out := make([][]any, len(order))
	for i, src := range order {
		out[i] = rows[src]
	}
	return out
}

// permuteStrings reorders values by order.
func permuteStrings(values []string, order []int) []string {
	out := make([]string, len(order))
	for i, src := range order {
		out[i] = values[src]
	}
	return out
}
