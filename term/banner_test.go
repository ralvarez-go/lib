package termkit_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/ralvarezdev/termkit"
)

func testBannerSpec() termkit.BannerSpec {
	return termkit.BannerSpec{
		Wordmark:      "AB\nCD",
		WordmarkWidth: 2,
		WordmarkGradient: []lipgloss.AdaptiveColor{
			{Light: "#000000", Dark: "#ffffff"},
		},
		BrandGlyph:      "*",
		Tagline:         "a tagline",
		CompactHeadline: "compact headline",
		PlainHeadline:   "plain headline",
		MinArtWidth:     20,
		MinArtHeight:    10,
		MarginTop:       1,
		MarginBottom:    1,
		FallbackWidth:   80,
	}
}

func TestHeaderCompactTierBelowThresholds(t *testing.T) {
	t.Parallel()

	spec := testBannerSpec()
	c := termkit.Capability{Color: false, Art: true}

	// Width below MinArtWidth falls back to the compact one-liner.
	got := c.Header(spec, spec.MinArtWidth-1, spec.MinArtHeight)
	if !strings.Contains(got, spec.CompactHeadline) {
		t.Fatalf("Header with narrow width = %q, want it to contain compact headline %q", got, spec.CompactHeadline)
	}
	if strings.Contains(got, spec.Tagline) {
		t.Fatalf("Header with narrow width = %q, want no tagline (full wordmark not rendered)", got)
	}

	// Height below MinArtHeight also falls back to the compact one-liner.
	got = c.Header(spec, spec.MinArtWidth, spec.MinArtHeight-1)
	if !strings.Contains(got, spec.CompactHeadline) {
		t.Fatalf("Header with short height = %q, want it to contain compact headline %q", got, spec.CompactHeadline)
	}
}

func TestHeaderFullTierAtThresholds(t *testing.T) {
	t.Parallel()

	spec := testBannerSpec()
	c := termkit.Capability{Color: false, Art: true}

	got := c.Header(spec, spec.MinArtWidth, spec.MinArtHeight)
	if !strings.Contains(got, spec.Tagline) {
		t.Fatalf("Header at thresholds = %q, want it to contain the tagline (full wordmark tier)", got)
	}
	if strings.Contains(got, spec.CompactHeadline) {
		t.Fatalf("Header at thresholds = %q, want no compact headline", got)
	}
}

// TestHeaderEmptyGradientDoesNotPanic guards the gradient-cycle divisor: a full
// wordmark with no gradient colors must render plain, not divide by zero.
func TestHeaderEmptyGradientDoesNotPanic(t *testing.T) {
	t.Parallel()

	spec := testBannerSpec()
	spec.WordmarkGradient = nil
	c := termkit.Capability{Color: false, Art: true}

	got := c.Header(spec, spec.MinArtWidth, spec.MinArtHeight)
	if !strings.Contains(got, spec.Tagline) {
		t.Fatalf("Header with no gradient = %q, want it to contain the tagline", got)
	}
}

func TestBannerPlainFallbackWhenNoArt(t *testing.T) {
	t.Parallel()

	spec := testBannerSpec()
	c := termkit.Capability{Color: true, Art: false, Width: 100}

	got := c.Banner(spec)
	if got != spec.PlainHeadline {
		t.Fatalf("Banner with Art=false = %q, want plain headline %q", got, spec.PlainHeadline)
	}
}

func TestBannerFallsBackToSpecWidth(t *testing.T) {
	t.Parallel()

	spec := testBannerSpec()
	c := termkit.Capability{Color: false, Art: true, Width: 0}

	got := c.Banner(spec)
	if got == "" {
		t.Fatal("Banner with Width=0 returned empty string")
	}
	if !strings.Contains(got, spec.Tagline) {
		t.Fatalf("Banner = %q, want it to contain the tagline", got)
	}
}
