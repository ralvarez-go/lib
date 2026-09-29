// Package termkit provides reusable terminal-UI primitives for Go CLIs: an
// adaptive color theme and lipgloss styles, terminal and color capability
// detection, a generic table descriptor and renderer, an output-capture buffer
// for rendering command results inside a TUI, and — in the chart subpackage —
// terminal charts.
//
// A Theme is a plain value handed to whatever renders (Capability, ResultView,
// the session), so two views can use different looks. See README.md for the
// API overview.
package termkit
