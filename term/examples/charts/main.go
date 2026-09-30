// Command charts renders every termkit chart type so they can be eyeballed in a
// real terminal.
//
//	go run ./examples/charts           # color auto-detected (on in a terminal)
//	go run ./examples/charts -color    # force color
//	go run ./examples/charts | less -R # see the non-art fallback when piped
package main

import (
	"flag"
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/ralvarezdev/termkit"
	"github.com/ralvarezdev/termkit/chart"
)

func main() {
	forceColor := flag.Bool("color", false, "force color output")
	flag.Parse()

	// termkit's Capability.Color only tells callers what to do; lipgloss decides
	// whether to actually emit color from its own profile (which is off when
	// stdout is a pipe). Force both so -color works in a pipe or CI capture.
	if *forceColor {
		lipgloss.SetColorProfile(termenv.TrueColor)
	}

	// Fixed width + Art so the shapes render the same whether this is run in a
	// terminal or piped; only the color flag changes the styling.
	capa := termkit.Capability{
		Theme: termkit.TokyoNight,
		Color: termkit.ColorEnabled(termkit.ColorAuto, false, *forceColor),
		Art:   true,
		Width: 66,
	}

	netWorth := chart.Chart{
		Title: "Net worth (last 12 months)",
		Series: []chart.Series{
			{Name: "assets", Values: []float64{12, 14, 13, 17, 16, 21, 24, 23, 27, 31, 30, 36}},
			{Name: "liabilities", Values: []float64{9, 9, 8, 8, 7, 7, 6, 6, 5, 5, 4, 4}},
		},
	}

	fmt.Println(capa.Theme.TitleStyle().Render("termkit/chart — line"))
	fmt.Println()
	fmt.Println(netWorth.Line(capa.Width, 13, capa))

	fmt.Println()
	fmt.Println(capa.Theme.TitleStyle().Render("termkit/chart — bars"))
	fmt.Println()
	fmt.Println(chart.BarChart{Bars: []chart.Bar{
		{Label: "Housing", Value: 1450},
		{Label: "Food", Value: 620},
		{Label: "Transport", Value: 310},
		{Label: "Utilities", Value: 180},
		{Label: "Fun", Value: 240},
	}}.Render(capa.Width, 11, capa))

	fmt.Println()
	fmt.Println(capa.Theme.TitleStyle().Render("termkit/chart — sparkline"))
	fmt.Println()
	fmt.Println(
		"  balance  " + chart.Spark{
			Values: []float64{3, 4, 4, 6, 5, 7, 9, 8, 11, 10, 13, 15},
		}.Render(
			capa.Width-10,
			capa,
		),
	)
	fmt.Println(
		"  spend    " + chart.Spark{Values: []float64{9, 2, 5, 3, 8, 4, 6, 2, 7, 5, 3, 6}}.Render(capa.Width-10, capa),
	)

	fmt.Println()
	fmt.Println(capa.Theme.TitleStyle().Render("termkit/chart — plain fallback (non-art terminals, pipes, CI)"))
	fmt.Println()
	fmt.Println(netWorth.Plain(capa.Width, capa))
}
