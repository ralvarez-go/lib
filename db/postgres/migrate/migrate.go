// Package migrate runs embedded goose migrations against Postgres. Each library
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

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver for UpDSN
)

// ErrConfigInvalid is returned when Config is missing its FS or TableName.
var ErrConfigInvalid = errors.New("migrate: Config.FS and Config.TableName are required")

// Config identifies one module's migrations.
type Config struct {
	// FS holds the goose .sql files, for example an embed.FS.
	FS fs.FS
	// TableName is the goose version table. Give each module its own, such as
	// "identity_schema_version", so modules do not share history.
	TableName string
	// Dir is a subdirectory of FS holding the files. Empty means the FS root.
	Dir string
}

// NewProvider builds a goose provider for cfg over db.
func NewProvider(db *sql.DB, cfg Config) (*goose.Provider, error) {
	if cfg.FS == nil || cfg.TableName == "" {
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
	p, err := goose.NewProvider(database.DialectPostgres, db, fsys, goose.WithTableName(cfg.TableName))
	if err != nil {
		return nil, fmt.Errorf("migrate: new provider: %w", err)
	}

	return p, nil
}

// Up applies every pending migration.
func Up(ctx context.Context, db *sql.DB, cfg Config) error {
	p, err := NewProvider(db, cfg)
	if err != nil {
		return fmt.Errorf("migrate: provider: %w", err)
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
		return fmt.Errorf("migrate: provider: %w", err)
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

// UpDSN opens dsn, applies every pending migration and closes the connection.
// Its signature matches pgtest.Config.Migrate via a closure, and it suits
// services that migrate once at start-up.
func UpDSN(ctx context.Context, dsn string, cfg Config) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("migrate: open: %w", err)
	}
	defer db.Close()

	return Up(ctx, db, cfg)
}
