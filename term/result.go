package termkit

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type (
	// Result is what a captured command run produced: a breadcrumb, any plain
	// messages, and either a table or a raw payload (e.g. JSON/YAML) to
	// render. Table and Raw are mutually exclusive content modes — when Table
	// is nil, a non-empty Raw is shown in a scrollable viewport instead.
	Result struct {
		Breadcrumb string
		Messages   []string
		Table      *Data
		Raw        string
	}

	// ResultView is a scrollable bubbletea model for one captured Result: the
	// breadcrumb and plain messages above either a scrollable table or a
	// scrollable raw-text viewport.
	ResultView struct {
		breadcrumb string
		messages   []string
		table      table.Model
		hasTable   bool
		raw        viewport.Model
		hasRaw     bool
		width      int
		height     int
		closed     bool
	}
)

const (
	// resultChromeRows is the non-content vertical space in a result view:
	// the breadcrumb line and the help line, with message lines counted
	// separately.
	resultChromeRows = 2
	resultHelp       = "(↑/↓ scroll · esc back to the menu)"
	resultEmpty      = "(no output)"
	// tableCellPadding is the horizontal padding bubbles/table adds around
	// each cell, kept here so column widths total the viewport width.
	tableCellPadding = 2
	// minColumnWidth is the narrowest a column is allowed to shrink to.
	minColumnWidth = 3
)

// NewResultView builds the result screen for a captured run. A non-nil
// result.Table becomes the scrollable table; otherwise a non-empty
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
	case result.Table != nil:
		data := *result.Table
		v.table = table.New(
			table.WithColumns(buildColumns(data, width)),
			table.WithRows(buildRows(data.Rows)),
			table.WithFocused(true),
			table.WithHeight(v.contentHeight(height)),
		)
		v.hasTable = true
	case result.Raw != "":
		v.raw = viewport.New(width, v.contentHeight(height))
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
		cols[i] = table.Column{Title: header, Width: max(minColumnWidth, widths[i])}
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

// buildRows stringifies every captured cell for the table widget.
func buildRows(rows [][]any) []table.Row {
	out := make([]table.Row, len(rows))
	for i, row := range rows {
		cells := make([]string, len(row))
		for j, cell := range row {
			cells[j] = fmt.Sprint(cell)
		}
		out[i] = table.Row(cells)
	}
	return out
}

// Init implements tea.Model.
func (v *ResultView) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model: esc/q close the result, and every other key is
// handed to the table or raw viewport so it can scroll.
//
//nolint:ireturn // required by the tea.Model interface this method implements
func (v *ResultView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		v.resize(size.Width, size.Height)
		return v, nil
	}

	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "esc", "q":
			v.closed = true
			return v, nil
		}
	}

	switch {
	case v.hasTable:
		var cmd tea.Cmd
		v.table, cmd = v.table.Update(msg)
		return v, cmd
	case v.hasRaw:
		var cmd tea.Cmd
		v.raw, cmd = v.raw.Update(msg)
		return v, cmd
	}
	return v, nil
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
		b.WriteString(v.table.View())
		b.WriteByte('\n')
	case v.hasRaw:
		b.WriteString(v.raw.View())
		b.WriteByte('\n')
	case len(v.messages) == 0:
		b.WriteString(MutedStyle.Render(resultEmpty))
		b.WriteByte('\n')
	}

	b.WriteString(MutedStyle.Render(resultHelp))
	return b.String()
}

// Closed reports whether esc/q has closed the result view.
func (v *ResultView) Closed() bool {
	return v.closed
}

// contentHeight is the total height the table or raw viewport may occupy.
func (v *ResultView) contentHeight(height int) int {
	return max(1, height-resultChromeRows-len(v.messages))
}

// resize stores the new terminal size and updates the table's or raw
// viewport's size.
func (v *ResultView) resize(width, height int) {
	v.width, v.height = width, height
	switch {
	case v.hasTable:
		v.table.SetWidth(width)
		v.table.SetHeight(v.contentHeight(height))
	case v.hasRaw:
		v.raw.Width = width
		v.raw.Height = v.contentHeight(height)
	}
}
