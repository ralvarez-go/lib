package output

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"

	termformat "go.ralva.dev/lib/term/format"
	termresult "go.ralva.dev/lib/term/result"
)

const (
	yamlIndent = 2
	jsonIndent = "  "
)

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
