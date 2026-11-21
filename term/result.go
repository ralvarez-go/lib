package term

import (
	"fmt"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type (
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

// SetKeys replaces the view's key bindings (the default is DefaultKeyMap).
func (v *ResultView) SetKeys(keys KeyMap) { v.keys = keys }

// SetTheme replaces the theme the view renders with (default TokyoNight).
func (v *ResultView) SetTheme(theme Theme) { v.theme = theme.OrDefault() }

// Closed reports whether esc/q has closed the result view.
func (v *ResultView) Closed() bool {
	return v.closed
}
