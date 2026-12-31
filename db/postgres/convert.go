// Package postgres holds small Postgres value-conversion helpers for pgx-backed
// stores: nullable text/UUID/decimal wrappers, pgx.ErrNoRows mapping and a
// row-mapping helper. It does not import testcontainers; the container test
// helper lives in the pgtest subpackage.
package postgres

import (
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"go.ralva.dev/lib/errkind"
)

// Text converts a plain Go string to a nullable pgtype.Text for INSERT/UPDATE params.
func Text(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}

// OptText converts an optional string to a nullable pgtype.Text: nil is NULL.
func OptText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}

	return Text(*s)
}

// TextPtr converts a nullable pgtype.Text back to an optional string: NULL is nil.
func TextPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String

	return &s
}

// Timestamptz converts t to a non-NULL pgtype.Timestamptz. A zero time is kept
// as a valid value; use OptTimestamptz to express NULL.
func Timestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

// OptTimestamptz converts an optional time to a nullable pgtype.Timestamptz:
// nil is NULL.
func OptTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}

	return Timestamptz(*t)
}

// TimePtr converts a nullable pgtype.Timestamptz back to an optional time:
// NULL is nil.
func TimePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time

	return &v
}

// Date converts t to a non-NULL pgtype.Date. A zero time is kept as a valid
// value; use the zero pgtype.Date to express NULL.
func Date(t time.Time) pgtype.Date {
	return pgtype.Date{Time: t, Valid: true}
}

// OptDate converts an optional time to a nullable pgtype.Date: nil is NULL.
//
// Deprecated: no caller in the workspace; build the pgtype.Date inline (Date
// for a value, the zero pgtype.Date for NULL).
func OptDate(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}

	return Date(*t)
}

// DatePtr converts a nullable pgtype.Date back to an optional time: NULL is
// nil.
//
// Deprecated: no caller in the workspace; read the pgtype.Date directly
// (Valid, Time).
func DatePtr(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	v := d.Time

	return &v
}

// DateVal converts a pgtype.Date to a time, with NULL as the zero time.
//
// Deprecated: no caller in the workspace; read the pgtype.Date directly
// (Valid, Time).
func DateVal(d pgtype.Date) time.Time {
	if !d.Valid {
		return time.Time{}
	}

	return d.Time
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

// UUIDOf converts a typed UUID (any [16]byte-based type, such as
// github.com/google/uuid.UUID) to a valid pgtype.UUID. Generic so postgres does
// not import a UUID package.
func UUIDOf[T ~[16]byte](u T) pgtype.UUID {
	return pgtype.UUID{Bytes: u, Valid: true}
}

// OptUUIDOf converts an optional typed UUID to a nullable pgtype.UUID: nil is
// NULL. See UUIDOf.
//
// Deprecated: no caller in the workspace; use UUIDOf for a value and the zero
// pgtype.UUID for NULL.
func OptUUIDOf[T ~[16]byte](u *T) pgtype.UUID {
	if u == nil {
		return pgtype.UUID{}
	}

	return UUIDOf(*u)
}

// UUIDPtr converts a nullable pgtype.UUID back to an optional typed UUID:
// NULL is nil. The type argument is explicit, e.g. UUIDPtr[uuid.UUID](u).
//
// Deprecated: no caller in the workspace; read the pgtype.UUID directly
// (Valid, Bytes).
func UUIDPtr[T ~[16]byte](u pgtype.UUID) *T {
	if !u.Valid {
		return nil
	}
	v := T(u.Bytes)

	return &v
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

// MapConflict maps a unique-constraint violation to conflict, wrapping any
// other non-nil error with op. It is the companion to [MapNoRows] for stores
// that return a conflict sentinel instead of an errkind.
func MapConflict(err, conflict error, op string) error {
	if err == nil {
		return nil
	}
	if IsUniqueViolation(err) {
		return conflict
	}

	return fmt.Errorf("%s: %w", op, err)
}

// MapErr classifies a query error into a [errkind] kind and, for an
// unclassified error, wraps it with op.
//
// A [pgx.ErrNoRows] becomes a [errkind.KindNotFound] error and a unique
// constraint violation (SQLSTATE 23505) a [errkind.KindConflict] one: the two
// cases every pgx store hand-classifies. The cause is kept, so a log still
// shows the driver error. Any other error is wrapped with op and stays
// unclassified, which a transport treats as an unexpected failure. A nil error
// maps to nil.
func MapErr(err error, op string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return errkind.New(errkind.KindNotFound, err) //nolint:wrapcheck // the typed kind is the classification
	}
	if IsUniqueViolation(err) {
		return errkind.New(errkind.KindConflict, err) //nolint:wrapcheck // the typed kind is the classification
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
