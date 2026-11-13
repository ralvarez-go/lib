package termkit

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type (
	// Result is what a captured command run produced: a breadcrumb, any plain
	// messages, and either one or more pages (tables, and/or panels such as a
	// chart) or a raw payload (e.g. JSON/YAML) to render. Pages and Raw are
	// mutually exclusive content modes — when Tables is empty, a non-empty Raw
	// is shown in a scrollable viewport instead.
	Result struct {
		Breadcrumb string
		Raw        string
		Messages   []string
		Tables     []Data
	}

	// resultPage is one rendered page of a ResultView: either a table (panel
	// nil) or a panel (panel non-nil), plus the title and row-action metadata
	// that apply to it.
	resultPage struct {
		panel    Panel
		title    string
		query    string
		headers  []string
		rows     [][]any
		actions  []RowAction
		ids      []string
		viewIDs  []string
		table    table.Model
		sortCol  int
		sortDesc bool
	}

	// ResultView is a scrollable bubbletea model for one captured Result: the
	// breadcrumb and plain messages above one scrollable page. Tab switches
	// the active page when there is more than one table/panel; a raw-text
	// result is shown in a scrollable viewport instead.
	ResultView struct {
		theme      Theme
		keys       KeyMap
		breadcrumb string
		messages   []string
		pages      []resultPage
		raw        viewport.Model
		input      textinput.Model
		active     int
		width      int
		height     int
		hasRaw     bool
		closed     bool
		filtering  bool
	}
)

const (
	// resultChromeRows is the non-content vertical space in a result view:
	// the breadcrumb line and the help line, with message lines (and, with
	// more than one page, the tab line) counted separately.
	resultChromeRows = 2
	resultEmpty      = "(no output)"
	// tableCellPadding is the horizontal padding bubbles/table adds around
	// each cell, kept here so column widths total the viewport width.
	tableCellPadding = 2
	// minColumnWidth is the narrowest a column is allowed to shrink to.
	minColumnWidth = 3
)

// ansiEscapePattern matches an SGR ANSI escape sequence (color, bold, …).
var ansiEscapePattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

// StripANSI removes any ANSI escape sequences from s. bubbles/table
// truncates and pads cell/header text with runewidth.Truncate, which counts
// raw bytes rather than visual width — a pre-styled cell (as every existing
// Row-builder across termkit's consumers produces, e.g. a colored source
// badge) gets truncated mid-escape-sequence and renders as corrupted
// garbage. There is no per-cell style hook in bubbles/table v1.0.0 to color
// safely after its own truncation, so table/header content is shown plain.
func StripANSI(s string) string {
	return ansiEscapePattern.ReplaceAllString(s, "")
}

// NewResultView builds the result screen for a captured run. Non-empty
// result.Tables become one page each — a bubbletea table, or a panel rendered
// by its own View when Data.Panel is set — switched between with Tab/Shift+Tab
// when there is more than one; otherwise a non-empty result.Raw is shown in a
// scrollable viewport; messages are shown above either, and "(no output)"
// stands in when there is nothing at all.
func NewResultView(result Result, width, height int) *ResultView {
	v := &ResultView{
		theme:      TokyoNight,
		breadcrumb: result.Breadcrumb,
		keys:       DefaultKeyMap(),
		messages:   result.Messages,
		width:      width,
		height:     height,
	}
	v.input = textinput.New()
	v.input.Prompt = "/ "
	v.input.Placeholder = "filter"
	v.input.CharLimit = 64
	v.input.Width = max(1, width-2)

	if len(result.Tables) > 0 {
		multi := len(result.Tables) > 1
		contentHeight := v.contentHeight(height, multi)
		v.pages = make([]resultPage, len(result.Tables))
		for i, data := range result.Tables {
			if data.Panel != nil {
				title := data.Title
				if title == "" {
					title = data.Panel.Title()
				}
				v.pages[i] = resultPage{title: title, panel: data.Panel}
				continue
			}
			v.pages[i] = resultPage{
				title:   data.Title,
				headers: data.Headers,
				rows:    data.Rows,
				table: table.New(
					table.WithColumns(buildColumns(data, width)),
					table.WithRows(buildRows(data.Rows)),
					table.WithFocused(true),
					table.WithHeight(contentHeight),
				),
				actions: data.Actions,
				ids:     data.IDs,
				viewIDs: data.IDs,
				sortCol: -1,
			}
		}
		return v
	}

	if result.Raw != "" {
		v.raw = viewport.New(width, v.contentHeight(height, false))
		v.raw.SetContent(result.Raw)
		v.hasRaw = true
	}

	return v
}

// buildColumns turns a table's headers into bubbles/table columns, sizing
// each column to its content but never letting the row exceed the viewport
// width.
func buildColumns(data Data, width int) []table.Column {
	naturals := make([]int, len(data.Headers))
	for i, header := range data.Headers {
		naturals[i] = lipgloss.Width(header)
	}
	for _, row := range data.Rows {
		for i := range naturals {
			if i < len(row) {
				if w := lipgloss.Width(fmt.Sprint(row[i])); w > naturals[i] {
					naturals[i] = w
				}
			}
		}
	}

	// Each rendered cell adds tableCellPadding around a col.Width-wide value.
	budget := max(len(naturals)*minColumnWidth, width-len(naturals)*tableCellPadding)
	widths := distributeWidths(naturals, budget)

	cols := make([]table.Column, len(data.Headers))
	for i, header := range data.Headers {
		cols[i] = table.Column{Title: StripANSI(header), Width: max(minColumnWidth, widths[i])}
	}
	return cols
}

// distributeWidths shrinks naturals proportionally to fit budget, never below
// minColumnWidth; when the content already fits, naturals are kept as-is.
func distributeWidths(naturals []int, budget int) []int {
	total := 0
	for _, w := range naturals {
		total += w
	}
	if total <= budget {
		return naturals
	}

	out := make([]int, len(naturals))
	remaining := budget
	for i, w := range naturals {
		if i == len(naturals)-1 {
			out[i] = max(minColumnWidth, remaining)
			break
		}
		share := w * budget / total
		share = min(max(share, minColumnWidth), remaining)
		out[i] = share
		remaining -= share
	}
	return out
}

// buildRows stringifies every captured cell for the table widget, stripping
// any ANSI styling a Row-builder applied (see StripANSI).
func buildRows(rows [][]any) []table.Row {
	out := make([]table.Row, len(rows))
	for i, row := range rows {
		cells := make([]string, len(row))
		for j, cell := range row {
			cells[j] = StripANSI(fmt.Sprint(cell))
		}
		out[i] = table.Row(cells)
	}
	return out
}

// isTable reports whether the page renders as a bubbletea table; false means
// it is a panel.
func (p resultPage) isTable() bool {
	return p.panel == nil
}

// hasPages reports whether the result has any table/panel pages (as opposed
// to a raw payload or messages only).
func (v *ResultView) hasPages() bool {
	return len(v.pages) > 0
}

// activePage returns the page currently shown, or the zero value when there
// are none.
func (v *ResultView) activePage() resultPage {
	if v.active < 0 || v.active >= len(v.pages) {
		return resultPage{}
	}
	return v.pages[v.active]
}

// Init implements tea.Model.
func (v *ResultView) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model: esc/q close the result, tab/shift+tab switch
// the active page when there is more than one, and every other key is handed
// to the active table (panels are static) or the raw viewport so it can
// scroll.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (v *ResultView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		v.resize(size.Width, size.Height)
		return v, nil
	}

	if key, ok := msg.(tea.KeyMsg); ok {
		if v.filtering {
			return v.updateFilter(key)
		}
		if cmd, handled := v.handleKey(key.String()); handled {
			return v, cmd
		}
	}
	if v.filtering {
		var blink tea.Cmd
		v.input, blink = v.input.Update(msg)

		return v, blink
	}

	switch {
	case v.hasPages():
		if page := v.activePage(); page.isTable() {
			var cmd tea.Cmd
			v.pages[v.active].table, cmd = page.table.Update(msg)
			return v, cmd
		}
	case v.hasRaw:
		var cmd tea.Cmd
		v.raw, cmd = v.raw.Update(msg)
		return v, cmd
	}
	return v, nil
}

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

// SetKeys replaces the view's key bindings (the default is DefaultKeyMap).
func (v *ResultView) SetKeys(keys KeyMap) { v.keys = keys }

// SetTheme replaces the theme the view renders with (default TokyoNight).
func (v *ResultView) SetTheme(theme Theme) { v.theme = theme.OrDefault() }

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

// Closed reports whether esc/q has closed the result view.
func (v *ResultView) Closed() bool {
	return v.closed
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
