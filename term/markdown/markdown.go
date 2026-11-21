// Package markdown renders Markdown to the terminal with glamour, styled
// from the active term palette so a rendered document tracks the same
// colors as the tables, charts, and forms around it.
//
// It is a subpackage (like chart and huh) so glamour's dependency tree is
// only pulled in by CLIs that actually render Markdown; the core packages stay
// dependency-light.
package markdown

import (
	"strings"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"

	termformat "go.ralva.dev/lib/term/format"
)

// defaultWidth is the wrap width when a caller passes a non-positive one.
const defaultWidth = 80

// Render renders src as Markdown word-wrapped to width columns, tinted with
// theme (zero: TokyoNight).
//
// Empty input, a non-positive width, or a render error leaves src unchanged, so
// a caller can always show something; glamour's leading and trailing blank
// lines are trimmed.
func Render(src string, width int, theme termformat.Theme) string {
	if strings.TrimSpace(src) == "" {
		return src
	}
	if width <= 0 {
		width = defaultWidth
	}

	renderer, err := glamour.NewTermRenderer(
		glamour.WithStyles(style(theme.OrDefault())),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return src
	}
	out, err := renderer.Render(src)
	if err != nil {
		return src
	}

	return strings.Trim(out, "\n")
}

// style is glamour's dark or light default config, retinted with theme's
// accent, info, brand, and muted colors. Only the pointer fields are replaced,
// never the pointed-to values, so the shared global config is not mutated.
func style(theme termformat.Theme) ansi.StyleConfig {
	dark := termformat.HasDarkBackground()

	cfg := styles.DarkStyleConfig
	if !dark {
		cfg = styles.LightStyleConfig
	}

	accent := termformat.AdaptiveHex(theme.Accent, dark)
	info := termformat.AdaptiveHex(theme.Info, dark)
	brand := termformat.AdaptiveHex(theme.Brand, dark)
	muted := termformat.AdaptiveHex(theme.Muted, dark)

	cfg.Heading.Color = &accent
	cfg.Link.Color = &info
	cfg.LinkText.Color = &info
	cfg.Item.Color = &accent
	cfg.Enumeration.Color = &accent
	cfg.Code.Color = &brand
	cfg.BlockQuote.Color = &muted

	// glamour's default H2–H6 styles keep their literal "## "/"### " Markdown
	// markers; drop them so a rendered heading reads as a heading.
	for _, heading := range []*ansi.StyleBlock{&cfg.H1, &cfg.H2, &cfg.H3, &cfg.H4, &cfg.H5, &cfg.H6} {
		heading.Color = &accent
		heading.Prefix = ""
	}

	return cfg
}
