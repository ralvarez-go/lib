package chart

import (
	"github.com/NimbleMarkets/ntcharts/barchart"

	termformat "go.ralva.dev/lib/term/format"
)

// BarChart is a titled set of labeled bars, rendered as a vertical bar chart.
type BarChart struct {
	Title string
	Bars  []Bar
}

// Bars renders bars as an untitled vertical bar chart; it is BarChart{Bars:
// bars}.Render.
func Bars(bars []Bar, width, height int, capa termformat.Capability) string {
	return BarChart{Bars: bars}.Render(width, height, capa)
}

// Render draws b as a vertical bar chart width columns wide and height rows
// tall, using ntcharts and the capability's theme. Each bar takes the next
// color in the theme cycle, left to right, and a non-empty title takes the
// first row. It returns "" when there are no bars, when the size is too small,
// or when capa.Art is false.
func (b BarChart) Render(width, height int, capa termformat.Capability) string {
	if len(b.Bars) == 0 || width < minChartDim || height < minChartDim || !capa.Art {
		return ""
	}

	chartHeight := height
	title := ""
	if b.Title != "" && chartHeight > minChartDim {
		title = TitleStyle(capa).Render(b.Title) + "\n"
		chartHeight--
	}

	data := make([]barchart.BarData, len(b.Bars))
	for i, bar := range b.Bars {
		data[i] = barchart.BarData{
			Label: bar.Label,
			Values: []barchart.BarValue{{
				Name:  bar.Label,
				Value: bar.Value,
				Style: SeriesStyle(i, capa),
			}},
		}
	}

	m := barchart.New(width, chartHeight, barchart.WithStyles(AxisStyle(capa), LabelStyle(capa)))
	m.PushAll(data)
	m.Draw()
	return title + m.View()
}
