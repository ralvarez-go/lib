// Package conv holds the domain-agnostic conversions the house services
// otherwise copy: slice maps, optional pointers, saturating narrowing and
// date/decimal parsing. It is the one vocabulary module with a dependency
// (shopspring/decimal), which is why it sits outside the stdlib-only rule.
//
// [ParseDate] and [FormatDate] speak one grammar: absolute ISO dates crossing
// a wire or a SQL column. A CLI's date *input* — "today", "-1m", "last monday"
// — is a different grammar and lives in go.ralva.dev/lib/term/datepicker. They
// are not duplicates; merging them would make every API accept "next tuesday".
package conv

import (
	"time"

	"github.com/shopspring/decimal"
)

// MapSlice maps every element of in through fn, producing a slice of the same
// length. It replaces the per-store conversion loops.
func MapSlice[S, T any](in []S, fn func(S) T) []T {
	out := make([]T, len(in))
	for i := range in {
		out[i] = fn(in[i])
	}

	return out
}

// Deref returns *p, or def when p is nil.
func Deref[T any](p *T, def T) T {
	if p == nil {
		return def
	}

	return *p
}

// OptString returns a pointer to s, or nil when s is empty.
func OptString(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

// DerefString returns the value behind an optional string, or "".
func DerefString(s *string) string { return Deref(s, "") }

// BoolPtr returns a pointer to b, or nil when b is false, the API default.
func BoolPtr(b bool) *bool {
	if !b {
		return nil
	}

	return &b
}

// ParseDate parses the API's YYYY-MM-DD; a bad value is the zero time.
func ParseDate(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)

	return t
}

// FormatDate formats t as the API's YYYY-MM-DD.
func FormatDate(t time.Time) string { return t.Format(time.DateOnly) }

// ParseDecimal parses the API's decimal string; a bad value is zero.
func ParseDecimal(s string) decimal.Decimal {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}

	return d
}

// OptDecimal returns a pointer to d's string, or nil when d is zero.
func OptDecimal(d decimal.Decimal) *string {
	if d.IsZero() {
		return nil
	}
	s := d.String()

	return &s
}

// DatePtr formats an optional date as a pointer to YYYY-MM-DD, or nil when t is
// nil. It is the pointer form of FormatDate.
func DatePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := FormatDate(*t)

	return &s
}

// ParseDatePtr parses an optional YYYY-MM-DD: nil stays nil, a bad value is a
// pointer to the zero time, as with ParseDate. It is the pointer form of
// ParseDate.
func ParseDatePtr(s *string) *time.Time {
	if s == nil {
		return nil
	}
	t := ParseDate(*s)

	return &t
}

// TimePtr formats an optional instant as a pointer to RFC 3339 with
// nanoseconds in UTC, or nil when t is nil. It suits version tokens and
// timestamps that must round-trip exactly.
func TimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)

	return &s
}

// DecimalPtr returns a pointer to d's string. Unlike OptDecimal it is never nil:
// a zero decimal is sent as "0".
func DecimalPtr(d decimal.Decimal) *string {
	s := d.String()

	return &s
}
