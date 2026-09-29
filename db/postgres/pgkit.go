// Package pgkit holds small Postgres value-conversion helpers for pgx-backed
// stores: nullable text/UUID/decimal wrappers, pgx.ErrNoRows mapping and a
// row-mapping helper. It does not import testcontainers; the container test
// helper lives in the pgtest subpackage.
package pgkit

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
)

// Text converts a plain Go string to a nullable pgtype.Text for INSERT/UPDATE params.
func Text(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}

// UUID parses s (a UUID string, or "" for no value) into a nullable pgtype.UUID
// for INSERT/UPDATE/WHERE params. An empty or malformed string yields the zero
// value (Valid: false).
func UUID(s string) pgtype.UUID {
	var u pgtype.UUID
	if s == "" {
		return u
	}
	if err := u.Scan(s); err != nil {
		return pgtype.UUID{}
	}

	return u
}

// UUIDString formats u as a UUID string, or "" when u is not valid.
func UUIDString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}

	return u.String()
}

// OptUUID converts an optional *string (nil when absent) to a nullable
// pgtype.UUID, e.g. for optional foreign-key columns.
func OptUUID(s *string) pgtype.UUID {
	if s == nil {
		return pgtype.UUID{}
	}

	return UUID(*s)
}

// NullDecimal wraps d in a decimal.NullDecimal for INSERT/UPDATE params.
// Valid when d is non-zero.
func NullDecimal(d decimal.Decimal) decimal.NullDecimal {
	if d.IsZero() {
		return decimal.NullDecimal{Valid: false}
	}

	return decimal.NullDecimal{Decimal: d, Valid: true}
}

// MapNoRows maps a query error to notFound when it is pgx.ErrNoRows, or wraps
// it with op otherwise. It collapses the repeated
// "if errors.Is(err, pgx.ErrNoRows) { return notFound }; return fmt.Errorf(...)"
// pattern used by single-row lookups.
func MapNoRows(err, notFound error, op string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound
	}

	return fmt.Errorf("%s: %w", op, err)
}

// MapRows maps every element of rows through fn, producing a slice of the same
// length. It replaces hand-rolled per-store conversion loops.
func MapRows[S any, T any](rows []S, fn func(S) T) []T {
	out := make([]T, len(rows))
	for i, r := range rows {
		out[i] = fn(r)
	}

	return out
}
