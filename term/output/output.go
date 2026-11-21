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
	"errors"
	"fmt"
)

// OutputFormat is one value of a command's --output/-o flag. Commands accept a
// subset of the formats; each command's usage text and completion are derived
// from that subset.
type OutputFormat string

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
