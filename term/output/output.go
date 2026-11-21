// Package output renders a command's result in the format the user asked for:
// a terminal table (optionally with a chart), or a machine-readable
// json/yaml/csv stream. It also records a run for an interactive session,
// where tables, messages, and chart panels become pages in the result view.
//
// It is the shared formatter for term's CLI consumers, so a command
// implements one render path and the same flags behave the same way across
// CLIs.
package output

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"go.yaml.in/yaml/v3"

	termformat "go.ralva.dev/lib/term/format"
	termresult "go.ralva.dev/lib/term/result"
)

// OutputFormat is one value of a command's --output/-o flag. Commands accept a
// subset of the formats; each command's usage text and completion are derived
// from that subset.
type OutputFormat string

// Formatter renders a command's result. When a capture is set, Table and
// Println record their data instead of writing, so the interactive session can
// render it inside the TUI.
type Formatter struct {
	out          io.Writer
	capability   *termformat.Capability
	capture      *termresult.Capture
	format       OutputFormat
	captureTitle string
	layout       termformat.TableLayout
	chartWidth   int
	chartHeight  int
	quiet        bool
	wrote        bool
}

// Options tunes a Formatter beyond its format: the color mode, an explicit
// palette, the table framing, and chart sizing. Zero values pick the defaults
// (auto color, TokyoNight, a boxed table, and a 40x10 chart).
type Options struct {
	ColorMode   string
	Theme       termformat.Theme
	NoColor     bool
	ForceColor  bool
	ChartWidth  int
	ChartHeight int
	// Layout frames table output: TableBoxed (zero value), TableBorderless, or
	// TableHeaderless. It has no effect on machine formats or a capture.
	Layout termformat.TableLayout
}

// The supported output formats. FormatText is the legacy spelling of
// FormatTable; FormatCSV and FormatChart are opt-in per command.
const (
	FormatTable OutputFormat = "table"
	FormatText  OutputFormat = "text"
	FormatJSON  OutputFormat = "json"
	FormatYAML  OutputFormat = "yaml"
	FormatCSV   OutputFormat = "csv"
	FormatChart OutputFormat = "chart"
)

const (
	yamlIndent = 2
	jsonIndent = "  "

	// minChartWidth is the narrowest a chart is drawn; narrower than this the
	// plot is unreadable, so the chart is skipped. chartHeight is the fixed
	// number of terminal rows a chart occupies.
	minChartWidth = 40
	chartHeight   = 10
)

// ErrCSVUnsupported is returned when CSV output is requested for a result that
// is not tabular.
var ErrCSVUnsupported = errors.New("csv output is not supported by this command (it has no table)")

// String returns the format's flag spelling.
func (f OutputFormat) String() string {
	return string(f)
}

// Valid reports whether f is one of the supported formats.
func (f OutputFormat) Valid() bool {
	switch f {
	case FormatTable, FormatText, FormatJSON, FormatYAML, FormatCSV, FormatChart:
		return true
	default:
		return false
	}
}

// Parse maps a configured or --output value to an OutputFormat. The empty
// string selects FormatTable, preserving the "unset means table" default; any
// other unrecognized value is an error so a typo fails at flag-parse time
// instead of silently rendering the table.
func Parse(format string) (OutputFormat, error) {
	f := OutputFormat(format)
	switch {
	case f == "":
		return FormatTable, nil
	case f.Valid():
		return f, nil
	default:
		return "", fmt.Errorf("unknown output format %q", format)
	}
}

// Names returns formats as plain strings, for a flag's usage text and shell
// completion.
func Names(formats []OutputFormat) []string {
	names := make([]string, len(formats))
	for i, f := range formats {
		names[i] = f.String()
	}
	return names
}

// New creates a Formatter writing to out (os.Stdout when nil) with the given
// format and color settings. colorMode is one of auto/always/never; an
// unrecognized mode falls back to auto.
func New(out io.Writer, format OutputFormat, colorMode string, noColor, forceColor bool) *Formatter {
	if out == nil {
		out = os.Stdout
	}
	if format == "" {
		format = FormatTable
	}
	parsed, _ := termformat.ParseColorMode(colorMode)
	capa := termformat.NewCapability(termformat.ColorEnabled(parsed, noColor, forceColor))
	return &Formatter{
		out:         out,
		format:      format,
		capability:  &capa,
		chartWidth:  minChartWidth,
		chartHeight: chartHeight,
	}
}

// NewWithOptions is New with explicit options: a palette and chart sizing on
// top of the color settings. A zero Theme keeps the default, and zero chart
// dimensions keep the defaults.
func NewWithOptions(out io.Writer, format OutputFormat, opts Options) *Formatter {
	f := New(out, format, opts.ColorMode, opts.NoColor, opts.ForceColor)
	if opts.Theme != (termformat.Theme{}) {
		f.SetTheme(opts.Theme)
	}
	if opts.ChartWidth > 0 || opts.ChartHeight > 0 {
		f.SetChartSize(opts.ChartWidth, opts.ChartHeight)
	}
	f.SetLayout(opts.Layout)

	return f
}

// SetCapture makes Table and Println record into c rather than writing, and
// nil restores normal writing.
func (f *Formatter) SetCapture(c *termresult.Capture) {
	f.capture = c
}

// SetTheme sets the palette the formatter paints tables, marks, and charts
// with. It overrides the default (TokyoNight), e.g. from a consumer's config.
func (f *Formatter) SetTheme(theme termformat.Theme) {
	f.capability.Theme = theme
}

// SetChartSize overrides the minimum width and fixed height a chart is drawn
// at, replacing the defaults (40 and 10 rows).
func (f *Formatter) SetChartSize(minWidth, height int) {
	f.chartWidth = minWidth
	f.chartHeight = height
}

// SetCaptureTitle labels the tables a capture records, e.g. the tab a
// multi-table result view shows. An explicit Table.Title overrides it.
func (f *Formatter) SetCaptureTitle(title string) {
	f.captureTitle = title
}

// SetLayout sets how tables are framed: TableBoxed (the default),
// TableBorderless, or TableHeaderless. It is ignored for machine formats and
// for a capture, whose table the session renders.
func (f *Formatter) SetLayout(layout termformat.TableLayout) {
	f.layout = layout
}

// Format returns the configured output format.
func (f *Formatter) Format() OutputFormat {
	return f.format
}

// Captured reports whether output is being recorded for the interactive
// session instead of written.
func (f *Formatter) Captured() bool {
	return f.capture != nil
}

// TableMode reports whether the formatter renders tables — used to guard
// footer lines that only make sense in table output.
func (f *Formatter) TableMode() bool {
	return f.format == FormatTable || f.format == FormatChart
}

// ColorOn reports whether color output is active.
func (f *Formatter) ColorOn() bool {
	return f.capability.Color
}

// JSON writes v as indented JSON to the formatter's writer. Under a capture it
// records the payload as the result's raw viewport instead of writing, so an
// interactive session can show -o json.
func (f *Formatter) JSON(v any) error {
	data, err := json.MarshalIndent(v, "", jsonIndent)
	if err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}
	if f.capture != nil {
		f.capture.SetRaw(string(data))
		return nil
	}
	if _, err := f.out.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write JSON: %w", err)
	}
	return nil
}

// YAML writes v as YAML to the formatter's writer.
func (f *Formatter) YAML(v any) error {
	enc := yaml.NewEncoder(f.out)
	enc.SetIndent(yamlIndent)
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("encode YAML: %w", err)
	}
	return nil
}

// Println writes a plain message to the formatter's writer, or records it as a
// message page under a capture.
func (f *Formatter) Println(msg string) {
	if f.quiet {
		return
	}
	if f.capture != nil {
		f.capture.AddMessage(msg)
		return
	}
	fmt.Fprintln(f.out, msg)
}

// Table renders a table with the given header and rows: numeric and
// duration-shaped columns are right-aligned automatically, known status
// keywords are colorized when color output is active, and an optional sort
// reorders rows by one column.
func (f *Formatter) Table(header []string, rows [][]any, sortBy ...termformat.Sort) {
	f.table("", header, rows, nil, nil, sortBy...)
}

// Auto dispatches to JSON, YAML, CSV, or tableFn depending on the configured
// format. tableFn receives the formatter so it can call f.Table(...); under CSV
// the same call writes the table as CSV, and a tableFn that never emits a table
// yields ErrCSVUnsupported.
func (f *Formatter) Auto(v any, tableFn func(*Formatter)) error {
	switch f.format {
	case FormatJSON:
		return f.JSON(v)
	case FormatYAML:
		return f.YAML(v)
	case FormatCSV:
		if tableFn == nil {
			return ErrCSVUnsupported
		}
		f.wrote, f.quiet = false, true
		tableFn(f)
		f.quiet = false
		if !f.wrote {
			return ErrCSVUnsupported
		}
		return nil
	default:
		if tableFn != nil {
			tableFn(f)
		} else {
			return f.JSON(v)
		}
		return nil
	}
}

// table renders one table: recorded into the capture under the interactive
// session, as CSV for -o csv, and written as text otherwise.
func (f *Formatter) table(
	title string,
	header []string,
	rows [][]any,
	ids []string,
	actions []termresult.RowAction,
	sortBy ...termformat.Sort,
) {
	f.tableLayout(f.layout, title, header, rows, ids, actions, sortBy...)
}

// tableLayout is table with an explicit frame, so a caller (see Render) can
// pick a layout per table instead of the formatter-wide one.
func (f *Formatter) tableLayout(
	layout termformat.TableLayout, title string, header []string, rows [][]any,
	ids []string, actions []termresult.RowAction, sortBy ...termformat.Sort,
) {
	var sort *termformat.Sort
	if len(sortBy) > 0 {
		sort = &sortBy[0]
	}
	if f.format == FormatCSV {
		f.writeCSV(header, termformat.SortRows(header, rows, sort))
		return
	}
	if f.capture != nil {
		rows, ids = sortRowsAndIDs(header, rows, ids, sort)
		if title == "" {
			title = f.captureTitle
		}
		f.capture.AddTable(termresult.Data{Title: title, Headers: header, Rows: rows, IDs: ids, Actions: actions})
		return
	}
	termformat.WriteTableStyled(f.out, header, rows, f.capability.Color, sort, layout, f.capability.ActiveTheme())
}

// writeCSV writes header and rows as RFC 4180 CSV.
func (f *Formatter) writeCSV(header []string, rows [][]any) {
	w := csv.NewWriter(f.out)
	_ = w.Write(header)
	for _, row := range rows {
		rec := make([]string, 0, len(row))
		for _, cell := range row {
			rec = append(rec, fmt.Sprint(cell))
		}
		_ = w.Write(rec)
	}
	w.Flush()
	f.wrote = true
}

// sortRowsAndIDs applies sort to rows and, when IDs are present, reorders them
// in step, so a captured table's IDs stay parallel to its sorted rows.
// termformat.SortRows cannot return the permutation, so each ID is appended to its
// row as a trailing cell for the sort and split back off, reusing term's own
// comparator rather than duplicating it.
func sortRowsAndIDs(
	header []string, rows [][]any, ids []string, sort *termformat.Sort,
) (sortedRows [][]any, sortedIDs []string) {
	if sort == nil {
		return rows, ids
	}
	if len(ids) != len(rows) {
		return termformat.SortRows(header, rows, sort), ids
	}
	const idHeader = "\x00row-id"
	withIDs := make([][]any, len(rows))
	for i, row := range rows {
		withIDs[i] = append(slices.Clone(row), ids[i])
	}
	sorted := termformat.SortRows(append(slices.Clone(header), idHeader), withIDs, sort)
	outRows := make([][]any, len(sorted))
	outIDs := make([]string, len(sorted))
	for i, row := range sorted {
		last := len(row) - 1
		outIDs[i] = fmt.Sprint(row[last])
		outRows[i] = row[:last]
	}
	return outRows, outIDs
}
