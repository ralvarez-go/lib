// Package migrate runs embedded goose migrations against SQLite. Each library
// or service passes its own migration files and its own version table, so
// several modules can migrate one database without colliding.
//
// It is a separate package so consumers that never migrate do not import goose.
package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"

	"github.com/ralvarezdev/sqlitekit"
)

// ErrConfigInvalid is returned when Config has no FS.
var ErrConfigInvalid = errors.New("migrate: Config.FS is required")

// Config identifies one module's migrations.
type Config struct {
	// FS holds the goose .sql files, for example an embed.FS.
	FS fs.FS
	// Dir is a subdirectory of FS holding the files. Empty means the FS root.
	Dir string
	// TableName is the goose version table. Empty keeps goose's default
	// ("goose_db_version"). Give each module its own, such as
	// "syncstate_schema_version", so modules do not share history.
	TableName string
}

// NewProvider builds a goose provider for cfg over db. No goose global state is
// touched.
func NewProvider(db *sql.DB, cfg Config) (*goose.Provider, error) {
	if cfg.FS == nil {
		return nil, ErrConfigInvalid
	}
	fsys := cfg.FS
	if cfg.Dir != "" {
		sub, err := fs.Sub(cfg.FS, cfg.Dir)
		if err != nil {
			return nil, fmt.Errorf("migrate: open %q: %w", cfg.Dir, err)
		}
		fsys = sub
	}
	var opts []goose.ProviderOption
	if cfg.TableName != "" {
		opts = append(opts, goose.WithTableName(cfg.TableName))
	}
	p, err := goose.NewProvider(database.DialectSQLite3, db, fsys, opts...)
	if err != nil {
		return nil, fmt.Errorf("migrate: new provider: %w", err)
	}

	return p, nil
}

// Up applies every pending migration.
func Up(ctx context.Context, db *sql.DB, cfg Config) error {
	p, err := NewProvider(db, cfg)
	if err != nil {
		return err
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("migrate: up: %w", err)
	}

	return nil
}

// Down rolls back the most recently applied migration.
func Down(ctx context.Context, db *sql.DB, cfg Config) error {
	p, err := NewProvider(db, cfg)
	if err != nil {
		return err
	}
	if _, err := p.Down(ctx); err != nil {
		return fmt.Errorf("migrate: down: %w", err)
	}

	return nil
}

// Version returns the applied schema version, or 0 when none is applied.
func Version(ctx context.Context, db *sql.DB, cfg Config) (int64, error) {
	p, err := NewProvider(db, cfg)
	if err != nil {
		return 0, err
	}
	v, err := p.GetDBVersion(ctx)
	if err != nil {
		return 0, fmt.Errorf("migrate: get version: %w", err)
	}

	return v, nil
}

// Status reports the applied or pending state of each migration.
func Status(ctx context.Context, db *sql.DB, cfg Config) ([]*goose.MigrationStatus, error) {
	p, err := NewProvider(db, cfg)
	if err != nil {
		return nil, err
	}
	st, err := p.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrate: status: %w", err)
	}

	return st, nil
}

// Open opens the database file at path like sqlitekit.Open and applies every
// pending migration in mig, closing the database if migration fails.
func Open(ctx context.Context, path string, cfg sqlitekit.Config, mig Config) (*sql.DB, error) {
	db, err := sqlitekit.Open(ctx, path, cfg)
	if err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if err := Up(ctx, db, mig); err != nil {
		_ = db.Close()

		return nil, err
	}

	return db, nil
}

// OpenMemory is Open over sqlitekit.OpenMemory, for tests.
func OpenMemory(ctx context.Context, cfg sqlitekit.Config, mig Config) (*sql.DB, error) {
	db, err := sqlitekit.OpenMemory(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if err := Up(ctx, db, mig); err != nil {
		_ = db.Close()

		return nil, err
	}

	return db, nil
}
