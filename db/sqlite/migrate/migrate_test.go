package migrate_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/ralvarezdev/sqlitekit"
	"github.com/ralvarezdev/sqlitekit/migrate"
)

func files(table string) fstest.MapFS {
	return fstest.MapFS{
		"sql/00001_create.sql": {
			Data: []byte(
				"-- +goose Up\nCREATE TABLE " + table + " (id INTEGER);\n-- +goose Down\nDROP TABLE " + table + ";\n"),
		},
		"sql/00002_seed.sql": {
			Data: []byte(
				"-- +goose Up\nINSERT INTO " + table + " VALUES (1);\n-- +goose Down\nDELETE FROM " + table + ";\n",
			),
		},
	}
}

func memDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sqlitekit.OpenMemory(t.Context(), sqlitekit.Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func TestUpVersionStatusDown(t *testing.T) {
	t.Parallel()
	db := memDB(t)
	cfg := migrate.Config{FS: files("alpha"), Dir: "sql", TableName: "alpha_schema_version"}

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
	if err := migrate.Up(t.Context(), db, cfg); err != nil {
		t.Fatalf("idempotent re-Up: %v", err)
	}
}

func TestModulesKeepSeparateHistory(t *testing.T) {
	t.Parallel()
	db := memDB(t)
	a := migrate.Config{FS: files("alpha"), Dir: "sql", TableName: "alpha_schema_version"}
	b := migrate.Config{FS: files("beta"), Dir: "sql", TableName: "beta_schema_version"}

	if err := migrate.Up(t.Context(), db, a); err != nil {
		t.Fatal(err)
	}
	if v, _ := migrate.Version(t.Context(), db, b); v != 0 {
		t.Fatalf("beta saw alpha's history: version %d", v)
	}
	if err := migrate.Up(t.Context(), db, b); err != nil {
		t.Fatalf("second module could not migrate the same database: %v", err)
	}
	var n int
	if err := db.QueryRowContext(
		t.Context(),
		`SELECT count(*) FROM sqlite_master WHERE name IN ('alpha_schema_version','beta_schema_version')`,
	).Scan(&n); err != nil || n != 2 {
		t.Fatalf("version tables = %d, err %v", n, err)
	}
}

func TestDefaultTableAndRootDir(t *testing.T) {
	t.Parallel()
	db := memDB(t)
	root := fstest.MapFS{"00001_a.sql": files("gamma")["sql/00001_create.sql"]}
	if err := migrate.Up(t.Context(), db, migrate.Config{FS: root}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(t.Context(),
		`SELECT count(*) FROM sqlite_master WHERE name = 'goose_db_version'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("default table present = %d, err %v", n, err)
	}
}

func TestOpenFileDB(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "m.db")
	cfg := migrate.Config{FS: files("delta"), Dir: "sql"}
	db, err := migrate.Open(t.Context(), path, sqlitekit.Config{}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM delta`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows = %d, err %v", n, err)
	}
	_ = db.Close()

	// Reopening is a no-op migration.
	db, err = migrate.Open(t.Context(), path, sqlitekit.Config{}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v, err := migrate.Version(t.Context(), db, cfg); err != nil || v != 2 {
		t.Fatalf("version = %d, err %v", v, err)
	}
}

func TestOpenMemoryAndFailure(t *testing.T) {
	t.Parallel()
	db, err := migrate.OpenMemory(t.Context(), sqlitekit.Config{}, migrate.Config{FS: files("eps"), Dir: "sql"})
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	bad := fstest.MapFS{"00001_bad.sql": {Data: []byte("-- +goose Up\nNOT SQL;\n")}}
	if _, err := migrate.OpenMemory(t.Context(), sqlitekit.Config{}, migrate.Config{FS: bad}); err == nil {
		t.Fatal("expected migration failure")
	}
	if _, err := migrate.Open(
		t.Context(),
		"",
		sqlitekit.Config{},
		migrate.Config{FS: bad},
	); !errors.Is(
		err,
		sqlitekit.ErrPathEmpty,
	) {
		t.Fatalf("err = %v, want ErrPathEmpty", err)
	}
}

func TestConfigValidation(t *testing.T) {
	t.Parallel()
	if _, err := migrate.NewProvider(nil, migrate.Config{}); !errors.Is(err, migrate.ErrConfigInvalid) {
		t.Fatalf("err = %v, want ErrConfigInvalid", err)
	}
}
