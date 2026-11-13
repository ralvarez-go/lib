// Package chart renders terminal charts for Go CLIs, using termkit's adaptive
// palette so a chart follows the same light/dark colors as the rest of a CLI.
//
// Charts are described, then rendered: a Chart — or Bars, or a value slice —
// says what to plot, and a renderer decides how, per terminal capability.
// Art-capable terminals get ntcharts (line, bar, sparkline); Plain uses
// asciigraph for color-free, non-art output such as pipes and CI logs.
//
// It is a subpackage rather than part of termkit itself so CLIs that only
// render tables and messages don't compile the charting libraries into their
// binary. See docs/charts-scope.md for the design.
package chart
