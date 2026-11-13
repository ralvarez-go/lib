package migrate_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"testing/fstest"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver

	"go.ralva.dev/lib/db/postgres/migrate"
	"go.ralva.dev/lib/db/postgres/pgtest"
)

func files(table string) fstest.MapFS {
	return fstest.MapFS{
		"sql/00001_create.sql": {
			Data: []byte(
				"-- +goose Up\nCREATE TABLE " + table + " (id int);\n-- +goose Down\nDROP TABLE " + table + ";\n",
			),
		},
		"sql/00002_seed.sql": {
			Data: []byte(
				"-- +goose Up\nINSERT INTO " + table + " VALUES (1);\n-- +goose Down\nDELETE FROM " + table + ";\n",
			),
		},
	}
}

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := pgtest.StartContainer(t, pgtest.Config{Image: "postgres:18-alpine"})
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func TestUpVersionStatusDown(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	cfg := migrate.Config{FS: files("alpha"), TableName: "alpha_schema_version", Dir: "sql"}

	if err := migrate.Up(t.Context(), db, cfg); err != nil {
		t.Fatal(err)
	}
	if v, err := migrate.Version(t.Context(), db, cfg); err != nil || v != 2 {
		t.Fatalf("version = %d, err %v; want 2", v, err)
	}
	var n int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM alpha`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("seed rows = %d, err %v", n, err)
	}
	st, err := migrate.Status(t.Context(), db, cfg)
	if err != nil || len(st) != 2 {
		t.Fatalf("status = %d entries, err %v", len(st), err)
	}

	if err := migrate.Down(t.Context(), db, cfg); err != nil {
		t.Fatal(err)
	}
	if v, _ := migrate.Version(t.Context(), db, cfg); v != 1 {
		t.Fatalf("version after Down = %d, want 1", v)
	}
}

func TestModulesKeepSeparateHistory(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	a := migrate.Config{FS: files("alpha"), TableName: "alpha_schema_version", Dir: "sql"}
	b := migrate.Config{FS: files("beta"), TableName: "beta_schema_version", Dir: "sql"}

	if err := migrate.Up(t.Context(), db, a); err != nil {
		t.Fatal(err)
	}
	if v, _ := migrate.Version(t.Context(), db, b); v != 0 {
		t.Fatalf("beta saw alpha's history: version %d", v)
	}
	if err := migrate.Up(t.Context(), db, b); err != nil {
		t.Fatalf("second module could not migrate the same database: %v", err)
	}
}

func TestUpDSN(t *testing.T) {
	t.Parallel()
	cfg := migrate.Config{FS: files("gamma"), TableName: "gamma_schema_version", Dir: "sql"}
	dsn := pgtest.StartContainer(t, pgtest.Config{
		Image:   "postgres:18-alpine",
		Migrate: func(ctx context.Context, dsn string) error { return migrate.UpDSN(ctx, dsn, cfg) },
	})
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM gamma`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows = %d, err %v", n, err)
	}
}

func TestConfigValidation(t *testing.T) {
	t.Parallel()
	for _, cfg := range []migrate.Config{{}, {FS: files("x")}, {TableName: "t"}} {
		if _, err := migrate.NewProvider(nil, cfg); !errors.Is(err, migrate.ErrConfigInvalid) {
			t.Fatalf("cfg %+v: err = %v, want ErrConfigInvalid", cfg, err)
		}
	}
}
