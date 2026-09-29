package output

import (
	"fmt"

	"github.com/ralvarezdev/termkit"
)

// TableSort names a column to sort a rendered table by, matched
// case-insensitively against its header. Desc reverses the order. It is an
// alias for termkit.Sort.
type TableSort = termkit.Sort

// Capture collects tables, messages, and chart panels a command emits instead
// of writing them. It is an alias for termkit.Capture.
type Capture = termkit.Capture

// TableData is one table captured instead of written. It is an alias for
// termkit.Data.
type TableData = termkit.Data

// Table describes a list view: its column headers and how to project one item
// into a row.
type Table[T any] struct {
	Row        func(T) []any
	Sort       *TableSort
	ID         func(T) string
	Headers    []string
	Actions    []termkit.RowAction
	Borderless bool
	Headerless bool
}

// Render writes items via the formatter's format (JSON/YAML encode items;
// table renders one row per item). Errors are wrapped as "render output".
func Render[T any](f *Formatter, items []T, t Table[T]) error {
	if err := f.Auto(items, func(out *Formatter) {
		out.table(
			t.Headers, termkit.Rows(items, termkitTable(t)), rowIDs(items, t), t.Actions,
			tableSortOpt(t.Sort)...)
	}); err != nil {
		return fmt.Errorf("render output: %w", err)
	}
	return nil
}

// RenderOne is Render for a single item: table mode renders the one row built
// by t.Row, while JSON/YAML encode the item itself.
func RenderOne[T any](f *Formatter, item T, t Table[T]) error {
	if err := f.Auto(item, func(out *Formatter) {
		out.table(
			t.Headers, termkit.Rows([]T{item}, termkitTable(t)), rowIDs([]T{item}, t), t.Actions,
			tableSortOpt(t.Sort)...)
	}); err != nil {
		return fmt.Errorf("render output: %w", err)
	}
	return nil
}

// RenderRows renders already-built rows. v is the JSON/YAML payload used for
// non-table formats.
func RenderRows(f *Formatter, v any, headers []string, rows [][]any, sortBy ...TableSort) error {
	if err := f.Auto(v, func(out *Formatter) {
		out.Table(headers, rows, sortBy...)
	}); err != nil {
		return fmt.Errorf("render output: %w", err)
	}
	return nil
}

// termkitTable narrows a Table to the termkit.Table the row builder needs.
func termkitTable[T any](t Table[T]) termkit.Table[T] {
	layout := termkit.TableBoxed
	switch {
	case t.Headerless:
		layout = termkit.TableHeaderless
	case t.Borderless:
		layout = termkit.TableBorderless
	}
	return termkit.Table[T]{
		Headers: t.Headers,
		Row:     t.Row,
		Sort:    t.Sort,
		Layout:  layout,
	}
}

// rowIDs projects items into their row-action IDs via t.ID, or nil when the
// table names no rows.
func rowIDs[T any](items []T, t Table[T]) []string {
	if t.ID == nil {
		return nil
	}
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = t.ID(item)
	}
	return ids
}

// tableSortOpt converts a sort pointer into Table's variadic argument, or nil
// when there is no sort.
func tableSortOpt(sort *termkit.Sort) []termkit.Sort {
	if sort == nil {
		return nil
	}
	return []termkit.Sort{*sort}
}
