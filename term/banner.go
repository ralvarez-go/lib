package termkit

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// BannerSpec is the caller-owned data for a Banner/Header: the wordmark art,
// its gradient, copy, and layout thresholds. termkit owns the mechanism
// (tier selection, centering, margins); the caller owns everything a banner
// says and looks like.
type BannerSpec struct {
	// Wordmark is the multi-row ASCII art rendered down WordmarkGradient.
	Wordmark string
	// BrandGlyph is the short glyph shown beside the tagline in the full
	// banner and before CompactHeadline in the compact tier.
	BrandGlyph string
	// Tagline is the line under the wordmark in the full banner.
	Tagline string
	// CompactHeadline is shown (with BrandGlyph) when the terminal is too
	// small for the full wordmark.
	CompactHeadline string
	// PlainHeadline is shown with no styling at all when Art is unavailable.
	PlainHeadline string
	// WordmarkGradient shades the wordmark row by row, cycling if there are
	// more rows than colors.
	WordmarkGradient []lipgloss.AdaptiveColor
	// WordmarkWidth is the column width each Wordmark row is padded to
	// before centering, so rows keep a shared left edge.
	WordmarkWidth int
	// MinArtWidth and MinArtHeight are the thresholds under which Header
	// drops to the compact tier.
	MinArtWidth  int
	MinArtHeight int
	// MarginTop and MarginBottom are blank rows added above/below Header's
	// rendered block.
	MarginTop    int
	MarginBottom int
	// FallbackWidth centers Banner's output when the terminal will not
	// report its width (c.Width == 0).
	FallbackWidth int
}

// Banner renders spec as a one-shot, top-level banner: the full gradient
// wordmark centered when the terminal is wide and tall enough, a compact
// one-line glyph + headline when it isn't, and a fully plain line when there
// is no art capability at all. It uses c.Width (falling back to
// spec.FallbackWidth when 0) and spec.MinArtHeight as Header's height.
func (c Capability) Banner(spec BannerSpec) string {
	if !c.Art {
		return spec.PlainHeadline
	}

	width := c.Width
	if width <= 0 {
		width = spec.FallbackWidth
	}

	return c.Header(spec, width, spec.MinArtHeight) + "\n" + c.Center(c.Muted(spec.Tagline), width)
}

// Header renders spec's top: the wordmark centered in width columns with a
// margin row above and below when there is room for it and height,
// otherwise a single compact line. It takes explicit width and height
// (rather than using c.Width) so a caller driving a live UI — e.g. a
// bubbletea picker — can call it every frame with the current
// tea.WindowSizeMsg dimensions.
func (c Capability) Header(spec BannerSpec, width, height int) string {
	top := strings.Repeat("\n", spec.MarginTop)
	bottom := strings.Repeat("\n", spec.MarginBottom)

	if width < spec.MinArtWidth || height < spec.MinArtHeight {
		line := c.Accent(spec.BrandGlyph+" "+spec.CompactHeadline, true)
		return top + c.Center(line, width) + bottom
	}

	return top + c.Center(c.wordmarkBlock(spec), width) + bottom
}

// wordmarkBlock renders spec's wordmark down the gradient with the tagline
// beneath it, as one block whose rows share a left edge.
func (c Capability) wordmarkBlock(spec BannerSpec) string {
	rows := strings.Split(spec.Wordmark, "\n")
	for i, row := range rows {
		rows[i] = c.gradientRow(spec, row, i)
	}

	line := c.Accent(spec.BrandGlyph+" ", false) + c.Paint(spec.Tagline, lipgloss.NewStyle().Bold(true))

	return lipgloss.JoinVertical(lipgloss.Center, strings.Join(rows, "\n"), line)
}

// gradientRow pads one wordmark row to the shared width and tints it with the
// gradient color for its position, cycling when there are more rows than
// colors. An empty gradient renders the row unstyled rather than dividing by
// zero.
func (c Capability) gradientRow(spec BannerSpec, row string, i int) string {
	padded := fmt.Sprintf("%-*s", spec.WordmarkWidth, row)
	if len(spec.WordmarkGradient) == 0 {
		return padded
	}
	return c.Paint(padded, lipgloss.NewStyle().Foreground(spec.WordmarkGradient[i%len(spec.WordmarkGradient)]))
}
