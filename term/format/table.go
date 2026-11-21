package format

import (
	"cmp"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
)

type (
	// Sort names a column to sort a rendered table by, matched
	// case-insensitively against its header. Desc reverses the order.
	Sort struct {
		Column string
		Desc   bool
	}

	// TableLayout selects how WriteTableStyled frames a table.
	TableLayout int

	// Table describes a list view: its column headers and how to project one
	// item into a row. Layout picks the framing: a box (the default), aligned
	// columns, or a bare list with no column titles.
	Table[T any] struct {
		Row     func(T) []any
		Sort    *Sort
		Headers []string
		Layout  TableLayout
	}
)

const (
	// TableBoxed is the default: a box around the table with a header row.
	TableBoxed TableLayout = iota

	// TableBorderless drops the box and header separators, leaving only
	// aligned columns with a header row.
	TableBorderless

	// TableHeaderless is TableBorderless without the header row, for a bare
	// aligned list with no column titles.
	TableHeaderless
)

// minutesPerHour converts the "h" token of a duration string ("8h") to minutes.
const minutesPerHour = 60

var (
	// borderlessStyle is go-pretty's border-free style: no box, no header
	// separator, columns separated by two spaces — the "aligned rows" look.
	borderlessStyle = table.Style{
		Name:    "Borderless",
		Box:     table.StyleBoxDefault,
		Color:   table.ColorOptionsDefault,
		Format:  table.FormatOptionsDefault,
		HTML:    table.DefaultHTMLOptions,
		Options: table.OptionsNoBordersAndSeparators,
		Title:   table.TitleOptionsDefault,
	}

	// numericColumnPattern matches a column of plain numbers or fmtDuration's
	// output ("8h", "15min", "8h 20min", "0min") — the shapes worth right-aligning.
	numericColumnPattern = regexp.MustCompile(`^-?\d+(\.\d+)?$|^\d+h( \d+min)?$|^\d+min$`)
)

// String returns the layout's name, for debugging.
func (l TableLayout) String() string {
	switch l {
	case TableBorderless:
		return "borderless"
	case TableHeaderless:
		return "headerless"
	default:
		return "boxed"
	}
}

// Rows projects items into table rows via t.Row.
func Rows[T any](items []T, t Table[T]) [][]any {
	rows := make([][]any, len(items))
	for i, item := range items {
		rows[i] = t.Row(item)
	}
	return rows
}

// WriteTable renders header and rows to w with the default boxed style:
// numeric and duration-shaped columns are right-aligned automatically, known
// status keywords (yes/no, draft/published/approved, pushed/stale/failed) are
// colorized when color output is active, and an optional sort reorders rows by
// one column.
func WriteTable(w io.Writer, header []string, rows [][]any, color bool, sort *Sort, theme Theme) {
	WriteTableStyled(w, header, rows, color, sort, TableBoxed, theme)
}

// WriteTableStyled is WriteTable with an explicit layout: TableBorderless
// renders aligned columns without a box or header separators; TableHeaderless
// additionally drops the header row itself, for a bare aligned list with no
// column titles (e.g. a name + description menu). header is still required
// with TableHeaderless — its length fixes the column count — but its text is
// never rendered. theme colors the header and status cells (zero: TokyoNight).
func WriteTableStyled(
	w io.Writer,
	header []string,
	rows [][]any,
	color bool,
	sort *Sort,
	layout TableLayout,
	theme Theme,
) {
	theme = theme.OrDefault()
	t := table.NewWriter()
	t.SetOutputMirror(w)

	if layout == TableBorderless || layout == TableHeaderless {
		t.SetStyle(borderlessStyle)
	} else {
		t.SetStyle(table.StyleLight)
	}
	// Columns size to their content; don't stretch a column to fill the
	// terminal, which would push trailing columns off-screen. Header text is
	// colored by us below (theme-driven), so go-pretty's own header color
	// and its upper-casing (which would otherwise mangle our ANSI codes) are
	// both turned off.
	t.SetAllowedRowLength(0)
	t.Style().Options.DoNotColorBordersAndSeparators = true
	t.Style().Color.Header = text.Colors{}
	t.Style().Format.Header = text.FormatDefault

	if layout != TableHeaderless {
		hdr := make(table.Row, len(header))
		for i, h := range header {
			upper := strings.ToUpper(h)
			if color {
				hdr[i] = theme.TitleStyle().Render(upper)
				continue
			}
			hdr[i] = upper
		}
		t.AppendHeader(hdr)
	}
	t.SetColumnConfigs(numericColumnConfigs(header, rows))

	for _, row := range rows {
		t.AppendRow(table.Row(colorizeRow(row, color, theme)))
	}

	if sort != nil {
		if col, ok := ColumnIndex(header, sort.Column); ok {
			// go-pretty resolves SortBy.Name by an exact, case-sensitive match
			// against the header text as actually appended — which is always
			// upper-cased above, unlike header/sort.Column here — so Number
			// (the column's 1-based index) is used instead, sidestepping that
			// entirely; it also still works in Headerless mode, where no
			// header row exists for Name to match against at all.
			t.SortBy([]table.SortBy{
				{Number: col + 1, CustomLess: sortLess(sort.Desc)},
			})
		}
	}

	t.Render()
}

// sortLess builds a go-pretty CustomLess comparator: numeric for a column of
// plain numbers or duration-shaped values ("8h 20min", "8h", "45min" — see
// numericColumnPattern), case-insensitive string comparison otherwise. Cell
// values may carry ANSI styling (colorizeRow's status-keyword coloring), so
// they're stripped before comparing either way.
func sortLess(desc bool) func(iStr, jStr string) int {
	return func(iStr, jStr string) int {
		c := compareCells(iStr, jStr)
		if desc {
			return -c
		}
		return c
	}
}

// SortRows applies sort to rows (for non-text consumers); it mirrors
// WriteTableStyled's own sorting — numeric for a column of plain numbers or
// duration-shaped values, case-insensitive string comparison otherwise.
func SortRows(header []string, rows [][]any, sort *Sort) [][]any {
	if sort == nil {
		return rows
	}
	idx, ok := ColumnIndex(header, sort.Column)
	if !ok {
		return rows
	}
	out := slices.Clone(rows)
	slices.SortStableFunc(out, func(a, b []any) int {
		c := compareCells(cellKey(a, idx), cellKey(b, idx))
		if sort.Desc {
			return -c
		}
		return c
	})
	return out
}

// compareCells compares two cell strings for sorting: numerically when both
// are plain numbers or duration-shaped ("8h 20min", "8h", "45min" — the same
// shapes numericColumnPattern matches for right-alignment), falling back to
// case-insensitive string comparison when either side isn't. ANSI styling
// (colorizeRow's status-keyword coloring) is stripped first either way.
func compareCells(a, b string) int {
	a, b = StripANSI(a), StripANSI(b)
	an, aok := sortableNumber(a)
	bn, bok := sortableNumber(b)
	if aok && bok {
		return cmp.Compare(an, bn)
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// sortableNumber returns a numeric sort key for s: its own value when s is a
// plain number, or its total minutes when s is duration-shaped. ok is false
// for anything else, so the caller falls back to string comparison.
func sortableNumber(s string) (float64, bool) {
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return n, true
	}
	if m, ok := durationMinutes(s); ok {
		return float64(m), true
	}
	return 0, false
}

// durationMinutes parses a duration-shaped string ("8h 20min", "8h", "45min")
// into its total minutes. ok is false for anything else, including an empty
// string (strings.Fields("") yields no tokens).
func durationMinutes(s string) (minutes int, ok bool) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return 0, false
	}
	for _, tok := range fields {
		switch {
		case strings.HasSuffix(tok, "min"):
			n, err := strconv.Atoi(strings.TrimSuffix(tok, "min"))
			if err != nil {
				return 0, false
			}
			minutes += n
		case strings.HasSuffix(tok, "h"):
			n, err := strconv.Atoi(strings.TrimSuffix(tok, "h"))
			if err != nil {
				return 0, false
			}
			minutes += n * minutesPerHour
		default:
			return 0, false
		}
	}
	return minutes, true
}

// numericColumnConfigs right-aligns every column whose values all look like
// plain numbers or an fmtDuration-shaped string ("8h", "15min", "8h 20min").
func numericColumnConfigs(header []string, rows [][]any) []table.ColumnConfig {
	configs := make([]table.ColumnConfig, 0, len(header))
	for col := range header {
		if !allCellsNumeric(rows, col) {
			continue
		}
		configs = append(configs, table.ColumnConfig{Number: col + 1, Align: text.AlignRight})
	}
	return configs
}

func allCellsNumeric(rows [][]any, col int) bool {
	if len(rows) == 0 {
		return false
	}
	for _, row := range rows {
		if col >= len(row) || !numericColumnPattern.MatchString(fmt.Sprint(row[col])) {
			return false
		}
	}
	return true
}

// colorizeRow wraps any cell whose string form is a known status keyword
// (case-insensitive) in that keyword's theme color, leaving other cells
// untouched.
func colorizeRow(row []any, colorOn bool, theme Theme) []any {
	if !colorOn {
		return row
	}
	out := make([]any, len(row))
	for i, cell := range row {
		cellText := fmt.Sprint(cell)
		if c, ok := theme.StatusColor(cellText); ok {
			out[i] = lipgloss.NewStyle().Foreground(c).Render(cellText)
			continue
		}
		out[i] = cell
	}
	return out
}

// MatchHeader returns header's entry that equals name case-insensitively, and
// whether one was found — a --sort flag's value comes from a user typing e.g.
// "duration" against a header rendered as "Duration".
//
// Deprecated: no caller in the workspace; use ColumnIndex and index the header.
func MatchHeader(header []string, name string) (string, bool) {
	idx, ok := ColumnIndex(header, name)
	if !ok {
		return "", false
	}

	return header[idx], true
}

// ColumnIndex returns the index of the header that equals name
// case-insensitively, and whether one was found.
func ColumnIndex(header []string, name string) (int, bool) {
	for i, h := range header {
		if strings.EqualFold(h, name) {
			return i, true
		}
	}

	return -1, false
}

func cellKey(row []any, idx int) string {
	if idx >= len(row) {
		return ""
	}
	return strings.ToLower(fmt.Sprint(row[idx]))
}

// CompareCells compares two rendered cell strings for sorting: numerically when
// both are numbers or duration-shaped, case-insensitively otherwise. ANSI
// styling is stripped first. It is [SortRows]'s comparator, exported for a
// caller that sorts its own rows.
func CompareCells(a, b string) int { return compareCells(a, b) }

// CellKey returns a row's cell at idx as the lower-cased string the comparator
// uses; an out-of-range idx is the empty string.
func CellKey(row []any, idx int) string { return cellKey(row, idx) }
