package output

import (
	"io"
	"os"

	termformat "go.ralva.dev/lib/term/format"
	termresult "go.ralva.dev/lib/term/result"
)

// Formatter renders a command's result. When a capture is set, Table and
// Println record their data instead of writing, so the interactive session can
// render it inside the TUI.
type Formatter struct {
	out          io.Writer
	capability   *termformat.Capability
	capture      *termresult.Capture
	format       OutputFormat
	captureTitle string
	layout       termformat.TableLayout
	chartWidth   int
	chartHeight  int
	quiet        bool
	wrote        bool
}

// Options tunes a Formatter beyond its format: the color mode, an explicit
// palette, the table framing, and chart sizing. Zero values pick the defaults
// (auto color, TokyoNight, a boxed table, and a 40x10 chart).
type Options struct {
	ColorMode   string
	Theme       termformat.Theme
	NoColor     bool
	ForceColor  bool
	ChartWidth  int
	ChartHeight int
	// Layout frames table output: TableBoxed (zero value), TableBorderless, or
	// TableHeaderless. It has no effect on machine formats or a capture.
	Layout termformat.TableLayout
}

const (
	// minChartWidth is the narrowest a chart is drawn; narrower than this the
	// plot is unreadable, so the chart is skipped. chartHeight is the fixed
	// number of terminal rows a chart occupies.
	minChartWidth = 40
	chartHeight   = 10
)

// New creates a Formatter writing to out (os.Stdout when nil) with the given
// format and color settings. colorMode is one of auto/always/never; an
// unrecognized mode falls back to auto.
func New(out io.Writer, format OutputFormat, colorMode string, noColor, forceColor bool) *Formatter {
	if out == nil {
		out = os.Stdout
	}
	if format == "" {
		format = FormatTable
	}
	parsed, _ := termformat.ParseColorMode(colorMode)
	capa := termformat.NewCapability(termformat.ColorEnabled(parsed, noColor, forceColor))
	return &Formatter{
		out:         out,
		format:      format,
		capability:  &capa,
		chartWidth:  minChartWidth,
		chartHeight: chartHeight,
	}
}

// NewWithOptions is New with explicit options: a palette and chart sizing on
// top of the color settings. A zero Theme keeps the default, and zero chart
// dimensions keep the defaults.
func NewWithOptions(out io.Writer, format OutputFormat, opts Options) *Formatter {
	f := New(out, format, opts.ColorMode, opts.NoColor, opts.ForceColor)
	if opts.Theme != (termformat.Theme{}) {
		f.SetTheme(opts.Theme)
	}
	if opts.ChartWidth > 0 || opts.ChartHeight > 0 {
		f.SetChartSize(opts.ChartWidth, opts.ChartHeight)
	}
	f.SetLayout(opts.Layout)

	return f
}

// SetCapture makes Table and Println record into c rather than writing, and
// nil restores normal writing.
func (f *Formatter) SetCapture(c *termresult.Capture) {
	f.capture = c
}

// SetTheme sets the palette the formatter paints tables, marks, and charts
// with. It overrides the default (TokyoNight), e.g. from a consumer's config.
func (f *Formatter) SetTheme(theme termformat.Theme) {
	f.capability.Theme = theme
}

// SetChartSize overrides the minimum width and fixed height a chart is drawn
// at, replacing the defaults (40 and 10 rows).
func (f *Formatter) SetChartSize(minWidth, height int) {
	f.chartWidth = minWidth
	f.chartHeight = height
}

// SetCaptureTitle labels the tables a capture records, e.g. the tab a
// multi-table result view shows. An explicit Table.Title overrides it.
func (f *Formatter) SetCaptureTitle(title string) {
	f.captureTitle = title
}

// SetLayout sets how tables are framed: TableBoxed (the default),
// TableBorderless, or TableHeaderless. It is ignored for machine formats and
// for a capture, whose table the session renders.
func (f *Formatter) SetLayout(layout termformat.TableLayout) {
	f.layout = layout
}

// Format returns the configured output format.
func (f *Formatter) Format() OutputFormat {
	return f.format
}

// Captured reports whether output is being recorded for the interactive
// session instead of written.
func (f *Formatter) Captured() bool {
	return f.capture != nil
}

// TableMode reports whether the formatter renders tables — used to guard
// footer lines that only make sense in table output.
func (f *Formatter) TableMode() bool {
	return f.format == FormatTable || f.format == FormatChart
}

// ColorOn reports whether color output is active.
func (f *Formatter) ColorOn() bool {
	return f.capability.Color
}
