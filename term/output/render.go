package output

import (
	"fmt"

	termformat "go.ralva.dev/lib/term/format"
	termresult "go.ralva.dev/lib/term/result"
)

// Table describes a list view: its column headers and how to project one item
// into a row. Sort names a column matched case-insensitively against Headers;
// ID names each item for row actions and Actions lists the keybindings offered
// for the selected row (both only consulted under a capture).
type Table[T any] struct {
	Sort *termformat.Sort
	Row  func(T) []any
	ID   func(T) string
	// Title labels the captured table (only consulted under a capture), e.g.
	// the tab a multi-table result view shows.
	Title      string
	Headers    []string
	Actions    []termresult.RowAction
	Borderless bool
	Headerless bool
}

// Render writes items via the formatter's format (JSON/YAML encode items;
// table renders one row per item). Errors are wrapped as "render output".
func Render[T any](f *Formatter, items []T, t Table[T]) error {
	if err := f.Auto(items, func(out *Formatter) {
		out.tableLayout(
			rowLayout(t), t.Title, t.Headers, termformat.Rows(items, termkitTable(t)), rowIDs(items, t), t.Actions,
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
		out.tableLayout(
			rowLayout(
				t,
			),
			t.Title,
			t.Headers,
			termformat.Rows([]T{item}, termkitTable(t)),
			rowIDs([]T{item}, t),
			t.Actions,
			tableSortOpt(t.Sort)...)
	}); err != nil {
		return fmt.Errorf("render output: %w", err)
	}
	return nil
}

// RenderRows renders already-built rows. v is the JSON/YAML payload used for
// non-table formats.
func RenderRows(f *Formatter, v any, headers []string, rows [][]any, sortBy ...termformat.Sort) error {
	return RenderRowsWith(f, v, headers, rows, nil, nil, sortBy...)
}

// RenderRowsWith is RenderRows for a row set that offers row actions: ids names
// each row and actions lists the keybindings shown for the selected row (both
// only consulted under a capture, and ids must be parallel to rows or nil). v
// is the JSON/YAML payload used for non-table formats.
func RenderRowsWith(
	f *Formatter, v any, headers []string, rows [][]any,
	ids []string, actions []termresult.RowAction, sortBy ...termformat.Sort,
) error {
	if err := f.Auto(v, func(out *Formatter) {
		out.table("", headers, rows, ids, actions, sortBy...)
	}); err != nil {
		return fmt.Errorf("render output: %w", err)
	}
	return nil
}

// termkitTable narrows a Table to the termformat.Table the row builder needs.
func termkitTable[T any](t Table[T]) termformat.Table[T] {
	return termformat.Table[T]{Row: t.Row}
}

// rowLayout maps a Table's framing flags to a term layout.
func rowLayout[T any](t Table[T]) termformat.TableLayout {
	switch {
	case t.Headerless:
		return termformat.TableHeaderless
	case t.Borderless:
		return termformat.TableBorderless
	default:
		return termformat.TableBoxed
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
func tableSortOpt(sort *termformat.Sort) []termformat.Sort {
	if sort == nil {
		return nil
	}
	return []termformat.Sort{*sort}
}
