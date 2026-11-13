// Package pgerr classifies PostgreSQL errors by SQLSTATE code. It wraps the
// errors.AsType[*pgconn.PgError](err) check every pgx-backed store repeats.
package pgerr

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// SQLSTATE codes; see https://www.postgresql.org/docs/current/errcodes-appendix.html.
const (
	// UniqueViolation is raised when a unique constraint or index is violated.
	UniqueViolation = "23505"
	// ForeignKeyViolation is raised when a foreign-key constraint is violated.
	ForeignKeyViolation = "23503"
	// RestrictViolation is raised when a RESTRICT foreign-key action blocks a
	// delete or update.
	RestrictViolation = "23001"
	// LockNotAvailable is raised when a lock cannot be acquired, for example
	// by a concurrent REFRESH of a continuous aggregate.
	LockNotAvailable = "55P03"
)

// HasCode reports whether err, or an error it wraps, is a *pgconn.PgError
// with the given SQLSTATE code.
func HasCode(err error, code string) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)

	return ok && pgErr.Code == code
}

// IsUniqueViolation reports whether err is a unique-constraint violation.
func IsUniqueViolation(err error) bool {
	return HasCode(err, UniqueViolation)
}

// IsForeignKeyViolation reports whether err is a foreign-key violation.
func IsForeignKeyViolation(err error) bool {
	return HasCode(err, ForeignKeyViolation)
}

// IsRestrictViolation reports whether err is a RESTRICT foreign-key violation.
func IsRestrictViolation(err error) bool {
	return HasCode(err, RestrictViolation)
}
