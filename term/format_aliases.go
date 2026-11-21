package term

import (
	"io"

	"go.ralva.dev/lib/term/format"
)

// This file is the compatibility shim of the term/format split. Every entry forwards to
// go.ralva.dev/lib/term/format, so a caller compiled against this package keeps working while the
// formatting code stops dragging cobra, bubbletea, huh, glamour and viper into its build. Slice 4 of
// docs/designs/2026-11-21-term-format-split.md removes it once consumers import term/format directly.

// Type aliases: identical types, so a value crosses either package freely.
type (
	// BannerSpec is a banner's text, gradient stops and width.
	BannerSpec = format.BannerSpec
	// Capability is the detected color capability of the terminal.
	Capability = format.Capability
	// ColorMode says when color is used.
	ColorMode = format.ColorMode
	// SelectAlign places a select's toggle.
	SelectAlign = format.SelectAlign
	// Sort names a table column to sort by.
	Sort = format.Sort
	// Status is the semantic class a rendered table colors a keyword with.
	Status = format.Status
	// Table describes a list view: its headers and how to project an item into a row.
	Table[T any] = format.Table[T]
	// TableLayout selects how WriteTableStyled frames a table.
	TableLayout = format.TableLayout
	// Theme is the palette a renderer colors with.
	Theme = format.Theme
)

// Constants forward to the format package.
const (
	// DividerWidth is the number of characters in Divider's line.
	DividerWidth = format.DividerWidth
	// NarrowWidth is the width below which a layout counts as narrow.
	NarrowWidth = format.NarrowWidth

	// ColorAuto enables color when stdout is a terminal.
	ColorAuto = format.ColorAuto
	// ColorAlways enables color unconditionally.
	ColorAlways = format.ColorAlways
	// ColorNever disables color.
	ColorNever = format.ColorNever

	// SelectAlignLeft left-aligns a select's toggle.
	SelectAlignLeft = format.SelectAlignLeft
	// SelectAlignCenter centers a select's toggle.
	SelectAlignCenter = format.SelectAlignCenter
	// SelectAlignRight right-aligns a select's toggle.
	SelectAlignRight = format.SelectAlignRight

	// StatusNone renders a keyword uncolored.
	StatusNone = format.StatusNone
	// StatusSuccess marks a positive outcome.
	StatusSuccess = format.StatusSuccess
	// StatusMuted marks a neutral outcome.
	StatusMuted = format.StatusMuted
	// StatusWarning marks a pending outcome.
	StatusWarning = format.StatusWarning
	// StatusInfo marks an informational outcome.
	StatusInfo = format.StatusInfo
	// StatusDanger marks a failure.
	StatusDanger = format.StatusDanger

	// TableBoxed frames a table in a box.
	TableBoxed = format.TableBoxed
	// TableBorderless drops the box and header separators.
	TableBorderless = format.TableBorderless
	// TableHeaderless also drops the header row.
	TableHeaderless = format.TableHeaderless
)

var (
	// TokyoNight is the package default theme.
	TokyoNight = format.TokyoNight
	// Catppuccin is the alternative theme.
	Catppuccin = format.Catppuccin
)

// Rows projects items into table rows.
func Rows[T any](items []T, t Table[T]) [][]any { return format.Rows(items, t) }

// WriteTableStyled renders a table in the requested layout; see format.WriteTableStyled.
func WriteTableStyled(
	w io.Writer,
	header []string,
	rows [][]any,
	color bool,
	sort *Sort,
	layout TableLayout,
	theme Theme,
) {
	format.WriteTableStyled(w, header, rows, color, sort, layout, theme)
}

// StripANSI removes ANSI escape sequences from s.
func StripANSI(s string) string { return format.StripANSI(s) }

// compareCells and cellKey are the comparator resultView sorts its columns with; the
// implementation is format's, so both views order a column the same way.
func compareCells(a, b string) int { return format.CompareCells(a, b) }

func cellKey(row []any, idx int) string { return format.CellKey(row, idx) }

// The rest forward directly; their documentation is the format package's.
var (
	// AdaptiveHex is format.AdaptiveHex.
	AdaptiveHex = format.AdaptiveHex
	// ColorEnabled is format.ColorEnabled.
	ColorEnabled = format.ColorEnabled
	// ColumnIndex is format.ColumnIndex.
	ColumnIndex = format.ColumnIndex
	// HasDarkBackground is format.HasDarkBackground.
	HasDarkBackground = format.HasDarkBackground
	// IsDumbTerminal is format.IsDumbTerminal.
	IsDumbTerminal = format.IsDumbTerminal
	// IsNarrow is format.IsNarrow.
	IsNarrow = format.IsNarrow
	// IsTTY is format.IsTTY.
	IsTTY = format.IsTTY
	// MatchHeader is format.MatchHeader.
	MatchHeader = format.MatchHeader
	// MaxWidth is format.MaxWidth.
	MaxWidth = format.MaxWidth
	// NewCapability is format.NewCapability.
	NewCapability = format.NewCapability
	// PadLeft is format.PadLeft.
	PadLeft = format.PadLeft
	// PadRight is format.PadRight.
	PadRight = format.PadRight
	// ParseColorMode is format.ParseColorMode.
	ParseColorMode = format.ParseColorMode
	// RegisterStatus is format.RegisterStatus.
	RegisterStatus = format.RegisterStatus
	// SortRows is format.SortRows.
	SortRows = format.SortRows
	// ThemeFor is format.ThemeFor.
	ThemeFor = format.ThemeFor
	// Themes is format.Themes.
	Themes = format.Themes
	// Truncate is format.Truncate.
	Truncate = format.Truncate
	// Width is format.Width.
	Width = format.Width
	// Wrap is format.Wrap.
	Wrap = format.Wrap
	// WriteTable is format.WriteTable.
	WriteTable = format.WriteTable
)
