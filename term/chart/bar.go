package chart

import (
	"github.com/NimbleMarkets/ntcharts/barchart"

	"github.com/ralvarezdev/termkit"
)

// Bars renders bars as a vertical bar chart width columns wide and height rows
// tall, using ntcharts and the active palette. Each bar takes the next color in
// the palette cycle, left to right. It returns "" when there are no bars, when
// the size is too small, or when cap.Art is false.
func Bars(bars []Bar, width, height int, capa termkit.Capability) string {
	if len(bars) == 0 || width < minChartDim || height < minChartDim || !capa.Art {
		return ""
	}

	data := make([]barchart.BarData, len(bars))
	for i, b := range bars {
		data[i] = barchart.BarData{
			Label: b.Label,
			Values: []barchart.BarValue{{
				Name:  b.Label,
				Value: b.Value,
				Style: SeriesStyle(i, capa.Color),
			}},
		}
	}

	m := barchart.New(width, height, barchart.WithStyles(AxisStyle(capa.Color), LabelStyle(capa.Color)))
	m.PushAll(data)
	m.Draw()
	return m.View()
}
