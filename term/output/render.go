package output

import (
	"fmt"

	"github.com/ralvarezdev/termkit"
)

// Table describes a list view: its column headers and how to project one item
// into a row. Sort names a column matched case-insensitively against Headers;
// ID names each item for row actions and Actions lists the keybindings offered
// for the selected row (both only consulted under a capture).
type Table[T any] struct {
	Headers []string
	Actions []termkit.RowAction
	// Title labels the captured table (only consulted under a capture), e.g.
	// the tab a multi-table result view shows.
	Title      string
	Sort       *termkit.Sort
	Row        func(T) []any
	ID         func(T) string
	Borderless bool
	Headerless bool
	// Row projects one item into a row; ID names it for row actions.
	Row func(T) []any
	ID  func(T) string
}

// Render writes items via the formatter's format (JSON/YAML encode items;
// table renders one row per item). Errors are wrapped as "render output".
func Render[T any](f *Formatter, items []T, t Table[T]) error {
	if err := f.Auto(items, func(out *Formatter) {
		out.tableLayout(
			rowLayout(t), t.Title, t.Headers, termkit.Rows(items, termkitTable(t)), rowIDs(items, t), t.Actions,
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
			rowLayout(t), t.Title, t.Headers, termkit.Rows([]T{item}, termkitTable(t)), rowIDs([]T{item}, t), t.Actions,
			tableSortOpt(t.Sort)...)
	}); err != nil {
		return fmt.Errorf("render output: %w", err)
	}
	return nil
}

// RenderRows renders already-built rows. v is the JSON/YAML payload used for
// non-table formats.
func RenderRows(f *Formatter, v any, headers []string, rows [][]any, sortBy ...termkit.Sort) error {
	return RenderRowsWith(f, v, headers, rows, nil, nil, sortBy...)
}

// RenderRowsWith is RenderRows for a row set that offers row actions: ids names
// each row and actions lists the keybindings shown for the selected row (both
// only consulted under a capture, and ids must be parallel to rows or nil). v
// is the JSON/YAML payload used for non-table formats.
func RenderRowsWith(
	f *Formatter, v any, headers []string, rows [][]any,
	ids []string, actions []termkit.RowAction, sortBy ...termkit.Sort,
) error {
	if err := f.Auto(v, func(out *Formatter) {
		out.table("", headers, rows, ids, actions, sortBy...)
	}); err != nil {
		return fmt.Errorf("render output: %w", err)
	}
	return nil
}

// termkitTable narrows a Table to the termkit.Table the row builder needs.
func termkitTable[T any](t Table[T]) termkit.Table[T] {
	return termkit.Table[T]{Row: t.Row}
}

// rowLayout maps a Table's framing flags to a termkit layout.
func rowLayout[T any](t Table[T]) termkit.TableLayout {
	switch {
	case t.Headerless:
		return termkit.TableHeaderless
	case t.Borderless:
		return termkit.TableBorderless
	default:
		return termkit.TableBoxed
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
