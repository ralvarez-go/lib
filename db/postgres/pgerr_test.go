package postgres_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	postgres "go.ralva.dev/lib/db/postgres"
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
		{"nil", nil, postgres.UniqueViolation, false, false, false},
		{"plain", errors.New("x"), postgres.UniqueViolation, false, false, false},
		{"unique", pg(postgres.UniqueViolation), postgres.UniqueViolation, true, true, false},
		{
			"wrapped unique", fmt.Errorf("insert: %w", pg(postgres.UniqueViolation)),
			postgres.UniqueViolation, true, true, false,
		},
		{"foreign key", pg(postgres.ForeignKeyViolation), postgres.ForeignKeyViolation, true, false, true},
		{"restrict", pg(postgres.RestrictViolation), postgres.RestrictViolation, true, false, false},
		{"lock", pg(postgres.LockNotAvailable), postgres.LockNotAvailable, true, false, false},
		{"other code", pg("42P01"), postgres.UniqueViolation, false, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := postgres.HasCode(tc.err, tc.code); got != tc.has {
				t.Errorf("HasCode = %v, want %v", got, tc.has)
			}
			if got := postgres.IsUniqueViolation(tc.err); got != tc.unique {
				t.Errorf("IsUniqueViolation = %v, want %v", got, tc.unique)
			}
			if got := postgres.IsForeignKeyViolation(tc.err); got != tc.fkey {
				t.Errorf("IsForeignKeyViolation = %v, want %v", got, tc.fkey)
			}
		})
	}
}

func TestIsRestrictViolation(t *testing.T) {
	t.Parallel()
	if !postgres.IsRestrictViolation(fmt.Errorf("delete: %w", &pgconn.PgError{Code: postgres.RestrictViolation})) {
		t.Error("wrapped 23001 not detected")
	}
	if postgres.IsRestrictViolation(&pgconn.PgError{Code: postgres.ForeignKeyViolation}) {
		t.Error("23503 misclassified as restrict")
	}
	if postgres.IsRestrictViolation(nil) {
		t.Error("nil misclassified")
	}
}
