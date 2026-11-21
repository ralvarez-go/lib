package output

import (
	"fmt"

	"go.ralva.dev/lib/term/chart"
	termformat "go.ralva.dev/lib/term/format"
	termresult "go.ralva.dev/lib/term/result"
)

// chartPanel adapts a line chart to term's Panel interface so a result view
// can show it as a page. It renders at the size the view hands it, so the chart
// reflows with the terminal; the title lives on the panel (shown in the tab
// line), so the chart itself is drawn without a redundant title.
type chartPanel struct {
	title  string
	series []chart.Series
	capa   termformat.Capability
	fit    chart.Fit
}

// barPanel is chartPanel's bar-chart counterpart.
type barPanel struct {
	title string
	bars  []chart.Bar
	capa  termformat.Capability
}

// Chart renders a titled line chart for series. On an art-capable table
// terminal it is written to the formatter's writer; under a capture it is added
// as a termresult.Panel page instead, so the interactive session shows the chart
// and the command's table as pages to Tab between. It is a no-op for JSON/YAML
// output and non-art terminals, so callers can request a chart unconditionally
// without corrupting machine-readable output. The bool reports whether a chart
// was written to the writer (false under a capture, where it becomes a page).
func (f *Formatter) Chart(title string, series []chart.Series) bool {
	return f.ChartWith(title, series, chart.FitStretch)
}

// ChartWith is Chart with an explicit fit: chart.FitNatural plots one point per
// column instead of stretching a short series across the full width.
func (f *Formatter) ChartWith(title string, series []chart.Series, fit chart.Fit) bool {
	if len(series) == 0 || !f.TableMode() || !f.capability.Art {
		return false
	}
	panel := &chartPanel{title: title, series: series, fit: fit, capa: *f.capability}
	if f.capture != nil {
		f.capture.AddPanel(panel)
		return false
	}
	return f.writePanel(title, panel)
}

// Bars renders a titled bar chart, with the same table/capture/no-art rules as
// Chart.
func (f *Formatter) Bars(title string, bars []chart.Bar) bool {
	if len(bars) == 0 || !f.TableMode() || !f.capability.Art {
		return false
	}
	panel := &barPanel{title: title, bars: bars, capa: *f.capability}
	if f.capture != nil {
		f.capture.AddPanel(panel)
		return false
	}
	return f.writePanel(title, panel)
}

// writePanel draws a chart panel to the formatter's writer, titled and sized
// for the terminal, and reports whether anything was written.
func (f *Formatter) writePanel(title string, panel termresult.Panel) bool {
	rendered := panel.View(max(f.chartWidth, f.capability.Width), f.chartHeight)
	if rendered == "" {
		return false
	}
	fmt.Fprintln(f.out, f.capability.ActiveTheme().TitleStyle().Render(title))
	fmt.Fprintln(f.out, rendered)
	return true
}

// Title implements termresult.Panel.
func (p *chartPanel) Title() string { return p.title }

// View implements termresult.Panel.
func (p *chartPanel) View(width, height int) string {
	return chart.Chart{Series: p.series, Fit: p.fit}.Line(width, height, p.capa)
}

// Title implements termresult.Panel.
func (p *barPanel) Title() string { return p.title }

// View implements termresult.Panel.
func (p *barPanel) View(width, height int) string {
	return chart.Bars(p.bars, width, height, p.capa)
}
