// Package xconv holds the domain-agnostic conversions the house services
// otherwise copy: slice maps, optional pointers and date/decimal parsing. It
// is the only corekit subpackage with a dependency (shopspring/decimal).
package xconv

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
//
//nolint:ireturn // T is the caller's concrete type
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
