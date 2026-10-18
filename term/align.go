package termkit

import "github.com/charmbracelet/lipgloss"

// SelectAlign is where a select's or confirm's value sits relative to its
// question.
//
// huh centers a confirm's Yes/No toggle inside a box as wide as
// max(buttons, title), so a longer question pushes the toggle further right.
// Two boolean fields on one screen then land on different columns and read as
// misaligned. SelectAlignLeft pins every toggle to the same column regardless
// of question length; the other two are for callers who prefer the widget's
// own centring or want the toggle against the far edge.
type SelectAlign int

const (
	// SelectAlignLeft puts the toggle at the start of the line, one column for
	// every field. This is the default, because it is the only alignment under
	// which a row of questions lines up.
	SelectAlignLeft SelectAlign = iota

	// SelectAlignCenter centers the toggle within the question's width, which
	// is huh's own default.
	SelectAlignCenter

	// SelectAlignRight puts the toggle against the far edge of the question's
	// width.
	SelectAlignRight
)

// String returns the align's name, for help text and diagnostics.
func (a SelectAlign) String() string {
	switch a {
	case SelectAlignCenter:
		return "center"
	case SelectAlignRight:
		return "right"
	case SelectAlignLeft:
		return "left"
	default:
		return "left"
	}
}

// Position maps a to the lipgloss position a widget aligns its value with.
// An out-of-range a falls back to SelectAlignLeft rather than panicking, so a
// zero value from an unset config still lines up.
func (a SelectAlign) Position() lipgloss.Position {
	switch a {
	case SelectAlignCenter:
		return lipgloss.Center
	case SelectAlignRight:
		return lipgloss.Right
	case SelectAlignLeft:
		return lipgloss.Left
	default:
		return lipgloss.Left
	}
}

// SelectAligns lists the supported alignments in menu order, for a help line
// or a completion list.
//
// Deprecated: no caller in the workspace; list the SelectAlign constants directly.
func SelectAligns() []SelectAlign {
	return []SelectAlign{SelectAlignLeft, SelectAlignCenter, SelectAlignRight}
}
