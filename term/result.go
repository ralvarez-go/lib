package termkit

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ansiEscapePattern matches an SGR ANSI escape sequence (color, bold, …).
var ansiEscapePattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

// stripANSI removes any ANSI escape sequences from s. bubbles/table
// truncates and pads cell/header text with runewidth.Truncate, which counts
// raw bytes rather than visual width — a pre-styled cell (as every existing
// Row-builder across termkit's consumers produces, e.g. a colored source
// badge) gets truncated mid-escape-sequence and renders as corrupted
// garbage. There is no per-cell style hook in bubbles/table v1.0.0 to color
// safely after its own truncation, so table/header content is shown plain.
func stripANSI(s string) string {
	return ansiEscapePattern.ReplaceAllString(s, "")
}

type (
	// Result is what a captured command run produced: a breadcrumb, any plain
	// messages, and either one or more tables or a raw payload (e.g.
	// JSON/YAML) to render. Tables and Raw are mutually exclusive content
	// modes — when Tables is empty, a non-empty Raw is shown in a scrollable
	// viewport instead.
	Result struct {
		Breadcrumb string
		Raw        string
		Messages   []string
		Tables     []Data
	}

	// ResultView is a scrollable bubbletea model for one captured Result: the
	// breadcrumb and plain messages above either a scrollable table (Tab
	// switches between tables when there is more than one) or a scrollable
	// raw-text viewport.
	ResultView struct {
		breadcrumb  string
		messages    []string
		tables      []table.Model
		tableTitles []string
		actions     [][]RowAction
		ids         [][]string
		raw         viewport.Model
		activeTable int
		width       int
		height      int
		hasTable    bool
		hasRaw      bool
		closed      bool
	}
)

const (
	// resultChromeRows is the non-content vertical space in a result view:
	// the breadcrumb line and the help line, with message lines (and, with
	// more than one table, the tab line) counted separately.
	resultChromeRows = 2
	resultHelp       = "(↑/↓ scroll · esc back to the menu)"
	resultHelpTabs   = "(↑/↓ scroll · tab next table · esc back to the menu)"
	resultEmpty      = "(no output)"
	// tableCellPadding is the horizontal padding bubbles/table adds around
	// each cell, kept here so column widths total the viewport width.
	tableCellPadding = 2
	// minColumnWidth is the narrowest a column is allowed to shrink to.
	minColumnWidth = 3
)

// NewResultView builds the result screen for a captured run. Non-empty
// result.Tables become one or more scrollable tables, switched between with
// Tab/Shift+Tab when there is more than one; otherwise a non-empty
// result.Raw is shown in a scrollable viewport; messages are shown above
// either, and "(no output)" stands in when there is nothing at all.
func NewResultView(result Result, width, height int) *ResultView {
	v := &ResultView{
		breadcrumb: result.Breadcrumb,
		messages:   result.Messages,
		width:      width,
		height:     height,
	}

	switch {
	case len(result.Tables) > 0:
		v.tables = make([]table.Model, len(result.Tables))
		v.tableTitles = make([]string, len(result.Tables))
		v.actions = make([][]RowAction, len(result.Tables))
		v.ids = make([][]string, len(result.Tables))
		multi := len(result.Tables) > 1
		for i, data := range result.Tables {
			v.tables[i] = table.New(
				table.WithColumns(buildColumns(data, width)),
				table.WithRows(buildRows(data.Rows)),
				table.WithFocused(true),
				table.WithHeight(v.contentHeight(height, multi)),
			)
			v.tableTitles[i] = data.Title
			v.actions[i] = data.Actions
			v.ids[i] = data.IDs
		}
		v.hasTable = true
	case result.Raw != "":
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
		cols[i] = table.Column{Title: stripANSI(header), Width: max(minColumnWidth, widths[i])}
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
// any ANSI styling a Row-builder applied (see stripANSI).
func buildRows(rows [][]any) []table.Row {
	out := make([]table.Row, len(rows))
	for i, row := range rows {
		cells := make([]string, len(row))
		for j, cell := range row {
			cells[j] = stripANSI(fmt.Sprint(cell))
		}
		out[i] = table.Row(cells)
	}
	return out
}

// Init implements tea.Model.
func (v *ResultView) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model: esc/q close the result, tab/shift+tab switch
// the active table when there is more than one, and every other key is
// handed to the active table or the raw viewport so it can scroll.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (v *ResultView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		v.resize(size.Width, size.Height)
		return v, nil
	}

	if key, ok := msg.(tea.KeyMsg); ok {
		if cmd, handled := v.handleKey(key.String()); handled {
			return v, cmd
		}
	}

	switch {
	case v.hasTable:
		var cmd tea.Cmd
		v.tables[v.activeTable], cmd = v.tables[v.activeTable].Update(msg)
		return v, cmd
	case v.hasRaw:
		var cmd tea.Cmd
		v.raw, cmd = v.raw.Update(msg)
		return v, cmd
	}
	return v, nil
}

// handleKey applies ResultView's own keybindings: close, table switch, and the
// active table's RowActions. handled is false when the key is none of those,
// so Update forwards it to the active table or viewport instead.
func (v *ResultView) handleKey(key string) (cmd tea.Cmd, handled bool) {
	switch key {
	case "esc", "q":
		v.closed = true
		return nil, true
	case "tab":
		if len(v.tables) > 1 {
			v.activeTable = (v.activeTable + 1) % len(v.tables)
		}
		return nil, true
	case "shift+tab":
		if len(v.tables) > 1 {
			v.activeTable = (v.activeTable - 1 + len(v.tables)) % len(v.tables)
		}
		return nil, true
	}

	if v.hasTable {
		if action, ok := v.matchAction(key); ok {
			return func() tea.Msg { return action }, true
		}
	}
	return nil, false
}

// View implements tea.Model.
func (v *ResultView) View() string {
	var b strings.Builder
	b.WriteString(TitleStyle.Render(v.breadcrumb))
	b.WriteByte('\n')

	for _, msg := range v.messages {
		b.WriteString(MutedStyle.Render(msg))
		b.WriteByte('\n')
	}

	switch {
	case v.hasTable:
		if len(v.tables) > 1 {
			b.WriteString(v.tabLine())
			b.WriteByte('\n')
		}
		b.WriteString(v.tables[v.activeTable].View())
		b.WriteByte('\n')
	case v.hasRaw:
		b.WriteString(v.raw.View())
		b.WriteByte('\n')
	case len(v.messages) == 0:
		b.WriteString(MutedStyle.Render(resultEmpty))
		b.WriteByte('\n')
	}

	b.WriteString(MutedStyle.Render(v.help()))
	return b.String()
}

// tabLine renders the active table's position ("Title (2/3)", or "Table 2/3"
// when the table has no Title) so it's clear more than one table is present.
func (v *ResultView) tabLine() string {
	label := fmt.Sprintf("Table %d/%d", v.activeTable+1, len(v.tables))
	if title := v.tableTitles[v.activeTable]; title != "" {
		label = fmt.Sprintf("%s (%d/%d)", title, v.activeTable+1, len(v.tables))
	}
	return AccentStyle.Render(label)
}

// help returns the key-hint line, mentioning Tab only when there is more
// than one table to switch between, and any RowActions the active table
// offers.
func (v *ResultView) help() string {
	if v.hasTable && v.activeTable < len(v.actions) && len(v.actions[v.activeTable]) > 0 {
		parts := []string{"↑/↓ scroll"}
		if len(v.tables) > 1 {
			parts = append(parts, "tab next table")
		}
		for _, a := range v.actions[v.activeTable] {
			parts = append(parts, a.Key+" "+a.Label)
		}
		parts = append(parts, "esc back to the menu")
		return "(" + strings.Join(parts, " · ") + ")"
	}
	if len(v.tables) > 1 {
		return resultHelpTabs
	}
	return resultHelp
}

// matchAction reports the RowActionMsg for key on the active table, when key
// matches one of its RowActions; ID is taken from the row currently under
// the cursor, or left empty when the table set no IDs or the cursor is out
// of range.
func (v *ResultView) matchAction(key string) (RowActionMsg, bool) {
	if v.activeTable >= len(v.actions) {
		return RowActionMsg{}, false
	}
	for _, a := range v.actions[v.activeTable] {
		if a.Key != key {
			continue
		}
		row := v.tables[v.activeTable].Cursor()
		var id string
		if ids := v.ids[v.activeTable]; row < len(ids) {
			id = ids[row]
		}
		return RowActionMsg{Table: v.activeTable, Row: row, ID: id, Key: a.Key}, true
	}
	return RowActionMsg{}, false
}

// Closed reports whether esc/q has closed the result view.
func (v *ResultView) Closed() bool {
	return v.closed
}

// contentHeight is the total height a table or the raw viewport may occupy.
// tabLine takes an extra row when there is more than one table.
func (v *ResultView) contentHeight(height int, tabLine bool) int {
	rows := resultChromeRows + len(v.messages)
	if tabLine {
		rows++
	}
	return max(1, height-rows)
}

// resize stores the new terminal size and updates every table's (or the raw
// viewport's) size, so switching tables after a resize doesn't show a stale
// size.
func (v *ResultView) resize(width, height int) {
	v.width, v.height = width, height
	switch {
	case v.hasTable:
		h := v.contentHeight(height, len(v.tables) > 1)
		for i := range v.tables {
			v.tables[i].SetWidth(width)
			v.tables[i].SetHeight(h)
		}
	case v.hasRaw:
		v.raw.Width = width
		v.raw.Height = v.contentHeight(height, false)
	}
}
