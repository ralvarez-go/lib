package term

import (
	"go.ralva.dev/lib/term/result"
)

// The result model lives in go.ralva.dev/lib/term/result so a renderer that only builds tables and
// panels does not compile this package's bubbletea surface. These aliases keep the root's API, and
// the types' methods come with the alias.
type (
	// Panel is a page of non-tabular content in a captured result.
	Panel = result.Panel
	// Data is one table (or panel) a command would have rendered.
	Data = result.Data
	// RowAction is a keybinding offered for the selected row.
	RowAction = result.RowAction
	// RowActionMsg reports that a RowAction fired.
	RowActionMsg = result.RowActionMsg
	// Capture collects what a command emits instead of writing it.
	Capture = result.Capture
	// Result is a captured run: a breadcrumb, messages, and pages or a raw payload.
	Result = result.Result
)
