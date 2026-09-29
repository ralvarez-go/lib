package termkit

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type (
	// Status is the semantic class a rendered table colors a status keyword
	// with. termkit ships a small vocabulary (see StatusColor) and a consumer
	// maps its own words onto one of these with RegisterStatus. StatusNone is
	// the zero value and renders uncolored.
	Status int
)

const (
	// StatusNone is the zero status: a keyword registered with it renders
	// uncolored.
	StatusNone Status = iota

	// StatusSuccess is a positive outcome (yes, approved, pushed).
	StatusSuccess

	// StatusMuted is a neutral or inactive outcome (no).
	StatusMuted

	// StatusWarning is a pending or stale outcome (draft, stale).
	StatusWarning

	// StatusInfo is an informational outcome (published).
	StatusInfo

	// StatusDanger is a failure (failed).
	StatusDanger
)

// statusKeywords is the process-wide keyword→Status registry StatusColor reads.
// It starts with termkit's own vocabulary and is extended by RegisterStatus;
// keys are lower-cased.
var statusKeywords = map[string]Status{
	"yes":       StatusSuccess,
	"approved":  StatusSuccess,
	"pushed":    StatusSuccess,
	"no":        StatusMuted,
	"draft":     StatusWarning,
	"stale":     StatusWarning,
	"published": StatusInfo,
	"failed":    StatusDanger,
}

// String returns the status's name, for debugging.
func (s Status) String() string {
	switch s {
	case StatusNone:
		return "none"
	case StatusSuccess:
		return "success"
	case StatusMuted:
		return "muted"
	case StatusWarning:
		return "warning"
	case StatusInfo:
		return "info"
	case StatusDanger:
		return "danger"
	default:
		return "status(" + strconv.Itoa(int(s)) + ")"
	}
}

// Color is the palette color a cell of status s renders in. It reads the live
// ColorXxx vars, not a snapshot, so a SetPalette call is reflected in the next
// render. StatusNone and any unknown status render uncolored.
func (s Status) Color() lipgloss.AdaptiveColor {
	switch s {
	case StatusSuccess:
		return ColorSuccess
	case StatusMuted:
		return ColorMuted
	case StatusWarning:
		return ColorWarning
	case StatusInfo:
		return ColorInfo
	case StatusDanger:
		return ColorDanger
	default:
		return lipgloss.AdaptiveColor{}
	}
}

// RegisterStatus adds a keyword (case-insensitive) to the vocabulary a
// rendered table colorizes, so a consumer's own words ("merged", "blocked")
// join termkit's defaults. A later registration replaces an earlier one; an
// empty keyword is ignored. Call it at start-up, before rendering.
func RegisterStatus(keyword string, status Status) {
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	if keyword == "" {
		return
	}

	statusKeywords[keyword] = status
}

// StatusColor returns the palette color a table cell whose text is keyword
// (case-insensitive) renders in, and whether keyword is in the vocabulary.
// Consumers extend the vocabulary with RegisterStatus.
func StatusColor(keyword string) (lipgloss.AdaptiveColor, bool) {
	status, ok := statusKeywords[strings.ToLower(strings.TrimSpace(keyword))]
	if !ok {
		return lipgloss.AdaptiveColor{}, false
	}

	return status.Color(), true
}
