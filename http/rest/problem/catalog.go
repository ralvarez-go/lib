package problem

import (
	"net/http"
	"strings"
)

// Entry overrides the type slug and title a Catalog derives for one status.
type Entry struct {
	// Slug is appended to Catalog.Prefix to form the problem type.
	Slug string
	// Title is the short, human-readable summary for the problem type.
	Title string
}

// Catalog builds problems whose type is a URI reference under Prefix, for
// APIs that publish per-status problem types instead of about:blank.
//
// RFC 9457 resolves a relative type reference against the request URI, so an
// absolute Prefix (for example "https://api.example.com/problems/") is the
// safer choice; a relative one such as "/problems/" is accepted.
type Catalog struct {
	// Overrides replaces the derived slug and title for a status. Statuses
	// without an override use the lower-cased, hyphenated HTTP status text
	// as the slug and the status text as the title.
	Overrides map[int]Entry
	// Prefix is prepended to every slug and should end in a separator.
	Prefix string
}

// FromStatus builds a problem for status with a type under c.Prefix. Unlike
// the package-level FromStatus, type and title are specific to the status,
// so a title that differs from the status text is allowed by RFC 9457. An
// override that leaves Slug or Title empty keeps the derived value for it.
func (c Catalog) FromStatus(status int, detail string) Problem {
	entry := c.entry(status)

	return Problem{
		Type:   c.Prefix + entry.Slug,
		Title:  entry.Title,
		Status: status,
		Detail: detail,
	}
}

// Typed builds a problem for status whose type is c.Prefix + slug, for the
// answers that carry a more specific type than their status implies (a 403
// "second-factor-required", a 503 "identity-unreachable"). The title is the
// status's title, from an override or the status text. An empty slug is the
// same as FromStatus.
func (c Catalog) Typed(status int, slug, detail string) Problem {
	p := c.FromStatus(status, detail)
	if slug != "" {
		p.Type = c.Prefix + slug
	}

	return p
}

// entry returns the slug and title for status: the override with any empty
// field filled in from the HTTP status text.
func (c Catalog) entry(status int) Entry {
	entry := c.Overrides[status]
	text := http.StatusText(status)
	if entry.Slug == "" {
		entry.Slug = strings.ToLower(strings.ReplaceAll(text, " ", "-"))
	}
	if entry.Title == "" {
		entry.Title = text
	}

	return entry
}
