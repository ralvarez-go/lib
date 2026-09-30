package pgerr_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ralvarezdev/pgkit/pgerr"
)

func TestPredicates(t *testing.T) {
	t.Parallel()

	pg := func(code string) error { return &pgconn.PgError{Code: code} }
	tests := []struct {
		name              string
		err               error
		code              string
		has, unique, fkey bool
	}{
		{"nil", nil, pgerr.UniqueViolation, false, false, false},
		{"plain", errors.New("x"), pgerr.UniqueViolation, false, false, false},
		{"unique", pg(pgerr.UniqueViolation), pgerr.UniqueViolation, true, true, false},
		{
			"wrapped unique", fmt.Errorf("insert: %w", pg(pgerr.UniqueViolation)),
			pgerr.UniqueViolation, true, true, false,
		},
		{"foreign key", pg(pgerr.ForeignKeyViolation), pgerr.ForeignKeyViolation, true, false, true},
		{"restrict", pg(pgerr.RestrictViolation), pgerr.RestrictViolation, true, false, false},
		{"lock", pg(pgerr.LockNotAvailable), pgerr.LockNotAvailable, true, false, false},
		{"other code", pg("42P01"), pgerr.UniqueViolation, false, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := pgerr.HasCode(tc.err, tc.code); got != tc.has {
				t.Errorf("HasCode = %v, want %v", got, tc.has)
			}
			if got := pgerr.IsUniqueViolation(tc.err); got != tc.unique {
				t.Errorf("IsUniqueViolation = %v, want %v", got, tc.unique)
			}
			if got := pgerr.IsForeignKeyViolation(tc.err); got != tc.fkey {
				t.Errorf("IsForeignKeyViolation = %v, want %v", got, tc.fkey)
			}
		})
	}
}

func TestIsRestrictViolation(t *testing.T) {
	t.Parallel()
	if !pgerr.IsRestrictViolation(fmt.Errorf("delete: %w", &pgconn.PgError{Code: pgerr.RestrictViolation})) {
		t.Error("wrapped 23001 not detected")
	}
	if pgerr.IsRestrictViolation(&pgconn.PgError{Code: pgerr.ForeignKeyViolation}) {
		t.Error("23503 misclassified as restrict")
	}
	if pgerr.IsRestrictViolation(nil) {
		t.Error("nil misclassified")
	}
}
