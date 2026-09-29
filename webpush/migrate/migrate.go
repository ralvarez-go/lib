// Package migrate applies webpush's database schema with a single call.
//
// It owns a dedicated goose version table (webpush_schema_version) so the
// consuming application's own migration history stays completely independent of
// webpush's — no shared sequence, no renumbering, no copied SQL files.
//
// Ordering: webpush creates the push_subscriptions table that application code
// references, so call Up before applying the application's own migrations.
//
// Typical use:
//
//	db, _ := sql.Open("pgx", dsn)
//	if err := migrate.Up(ctx, db); err != nil { ... }
//	// ... then run the application's own migrations
package migrate

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"

	pgmigrate "github.com/ralvarezdev/pgkit/migrate"

	"github.com/ralvarezdev/webpush/migrations"
)

// Dialect is the database dialect webpush's migrations target.
const Dialect = database.DialectPostgres

// TableName is the dedicated goose version table webpush records its schema
// history in, kept separate from the consumer's own migration table.
const TableName = "webpush_schema_version"

// config binds pgkit's migration runner to webpush's embedded files and its
// dedicated version table.
func config() pgmigrate.Config {
	return pgmigrate.Config{FS: migrations.FS, TableName: TableName}
}

// NewProvider builds a goose Provider bound to webpush's embedded migrations
// and dedicated version table. Use it directly when you want to orchestrate
// migrations yourself (custom ordering, telemetry, a shared transaction);
// otherwise prefer Up.
func NewProvider(db *sql.DB) (*goose.Provider, error) {
	return pgmigrate.NewProvider(db, config())
}

// Up applies all pending webpush migrations. It is idempotent and safe to call
// on every boot.
func Up(ctx context.Context, db *sql.DB) error {
	return pgmigrate.Up(ctx, db, config())
}

// Down rolls back the most recently applied webpush migration.
func Down(ctx context.Context, db *sql.DB) error {
	return pgmigrate.Down(ctx, db, config())
}

// Version returns the current applied webpush schema version (0 if none).
func Version(ctx context.Context, db *sql.DB) (int64, error) {
	return pgmigrate.Version(ctx, db, config())
}

// Status returns the applied/pending state of each webpush migration.
func Status(ctx context.Context, db *sql.DB) ([]*goose.MigrationStatus, error) {
	return pgmigrate.Status(ctx, db, config())
}
