// Package termkit provides reusable terminal-UI primitives for Go CLIs: an
// adaptive color palette and lipgloss styles, terminal and color capability
// detection, a generic table descriptor and renderer, an output-capture buffer
// for rendering command results inside a TUI, and — in the chart subpackage —
// terminal charts.
//
// The palette is package-level state swapped wholesale by SetPalette, so every
// renderer in a process follows one look. See README.md for the API overview.
package termkit
