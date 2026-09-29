package pgtest_test

import (
	"context"
	"testing"

	"github.com/ralvarezdev/pgkit/pgtest"
)

func TestNewPoolAndMigrate(t *testing.T) {
	t.Parallel()

	migrated := false
	pool := pgtest.NewPool(t, pgtest.Config{
		Image: "postgres:18-alpine",
		Migrate: func(ctx context.Context, dsn string) error {
			migrated = true

			return nil
		},
	})

	if !migrated {
		t.Fatal("Migrate was not called")
	}
	var one int
	if err := pool.QueryRow(context.Background(), "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Fatalf("SELECT 1 = %d, err %v", one, err)
	}
}
