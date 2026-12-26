// Package idempotency is a Postgres store for Idempotency-Key handling: it
// claims a key for the first request, remembers the response, and tells a
// retry whether to replay it, wait, or reject a key reused with a different
// body.
//
// Create the table before use, either by running the embedded goose migration
// (Migrations, with MigrationsTable as its version table) through postgres/migrate,
// or by applying Schema with your own migration tool. The store needs no
// generated code and no extension; it works on any supported Postgres.
package idempotency

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"embed"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	contract "go.ralva.dev/lib/http/rest/idempotency"
)

// Record states, re-exported from the shared contract.
const (
	// StatusPending means a request holds the key and has not finished.
	StatusPending = contract.StatusPending
	// StatusCompleted means the response is stored and can be replayed.
	StatusCompleted = contract.StatusCompleted
)

const (
	// DefaultPendingTimeout is how long a pending claim is trusted before
	// another request may take the key over.
	DefaultPendingTimeout = 2 * time.Minute
	// DefaultKeyTTL is how long a record is kept, in RunCleanup.
	DefaultKeyTTL = 48 * time.Hour
	// DefaultCleanupInterval is how often RunCleanup prunes.
	DefaultCleanupInterval = time.Hour

	// reserveAttempts bounds the reserve/read race with a concurrent Release.
	reserveAttempts = 3
)

const reserveSQL = `
INSERT INTO idempotency_keys (idempotency_key, owner, route, request_hash, token)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (idempotency_key, owner, route) DO UPDATE
   SET request_hash = EXCLUDED.request_hash, token = EXCLUDED.token,
       status = 'pending', response_status = NULL, response_content_type = NULL,
       response_body = NULL, created_at = now(), completed_at = NULL
 WHERE idempotency_keys.status = 'pending'
   AND idempotency_keys.created_at < now() - make_interval(secs => $6)
RETURNING token`

const getSQL = `
SELECT status, request_hash, response_status, response_content_type, response_body
  FROM idempotency_keys
 WHERE idempotency_key = $1 AND owner = $2 AND route = $3`

const completeSQL = `
UPDATE idempotency_keys
   SET status = 'completed', response_status = $5, response_content_type = $6,
       response_body = $7, completed_at = now()
 WHERE idempotency_key = $1 AND owner = $2 AND route = $3 AND token = $4
   AND status = 'pending'`

const releaseSQL = `
DELETE FROM idempotency_keys
 WHERE idempotency_key = $1 AND owner = $2 AND route = $3 AND token = $4
   AND status = 'pending'`

const (
	// MigrationsDir is the directory of Migrations that holds the .sql files.
	MigrationsDir = "migrations"
	// MigrationsTable is the goose version table for Migrations, kept apart from
	// the consumer's own history.
	MigrationsTable = "idempotency_schema_version"

	schemaFile = MigrationsDir + "/00001_create_idempotency_keys.sql"
)

// Migrations holds the goose migration that creates the idempotency_keys
// table, under MigrationsDir. Run it with postgres/migrate:
//
//	migrate.Up(ctx, db, migrate.Config{
//		FS: idempotency.Migrations, Dir: idempotency.MigrationsDir,
//		TableName: idempotency.MigrationsTable,
//	})
//
// The table is created IF NOT EXISTS, so running it against a database whose
// table came from an earlier copy of Schema changes nothing; its Down step
// still drops the table.
//
//go:embed migrations/*.sql
var Migrations embed.FS

// Schema is the SQL that creates the idempotency_keys table: the Up section of
// the embedded migration. It is idempotent (IF NOT EXISTS), so it can be run
// from a migration tool or a test setup.
var Schema = upSection() //nolint:gochecknoglobals // derived once from the embedded migration

// ErrLostClaim means the claim no longer owns its key: it completed or was
// released already, or it timed out and another request took the key over.
// It is the shared contract's error, so errors.Is works across packages.
var ErrLostClaim = contract.ErrLostClaim

// Store implements the shared contract.
var _ contract.Store[Claim] = (*Store)(nil)

// Status is the state of a stored idempotency record.
type Status = contract.Status

// DB is the subset of *pgxpool.Pool, *pgx.Conn and pgx.Tx the store uses.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Config tunes a Store. The zero value is usable.
type Config struct {
	// PendingTimeout is how long a pending claim blocks other requests before
	// it is considered abandoned (the handler crashed or Complete failed) and
	// the key can be claimed again. Defaults to DefaultPendingTimeout. Set it
	// above the slowest legitimate request.
	PendingTimeout time.Duration
}

// Store persists claims and outcomes.
type Store struct {
	db             DB
	pendingTimeout time.Duration
}

// Claim is proof that the caller owns a key. Pass it to Complete or Release.
type Claim struct {
	Key   string
	Owner string
	Route string
	token string
}

// Record describes an earlier attempt that holds the key.
type Record = contract.Record

// CleanupConfig tunes RunCleanup. The zero value is usable.
type CleanupConfig struct {
	// Logger receives prune failures. Nil means slog.Default().
	Logger *slog.Logger
	// Interval is the time between prunes. Defaults to DefaultCleanupInterval.
	Interval time.Duration
	// TTL is how long records are kept. Defaults to DefaultKeyTTL.
	TTL time.Duration
}

// New builds a Store over db.
func New(db DB, cfg Config) *Store {
	if cfg.PendingTimeout <= 0 {
		cfg.PendingTimeout = DefaultPendingTimeout
	}

	return &Store{db: db, pendingTimeout: cfg.PendingTimeout}
}

// Reserve claims (key, owner, route) for a new request.
//
// When existing is nil the caller owns the key and must call Complete (the
// response is final, including a 4xx) or Release (a 5xx, so a retry runs
// fresh) with the returned claim. When existing is not nil another attempt
// holds the key: a StatusCompleted record is safe to replay, a StatusPending
// one means the original request is still in flight, and a RequestHash that
// differs from requestHash means the key was reused with a different body.
//
// A pending claim older than PendingTimeout is treated as abandoned and is
// taken over, so a failed Complete cannot block the key forever.
func (s *Store) Reserve(ctx context.Context, key, owner, route, requestHash string) (Claim, *Record, error) {
	claim := Claim{Key: key, Owner: owner, Route: route, token: rand.Text()}

	for range reserveAttempts {
		var got string
		err := s.db.QueryRow(ctx, reserveSQL,
			key, owner, route, requestHash, claim.token, s.pendingTimeout.Seconds()).Scan(&got)
		if err == nil {
			return claim, nil, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return Claim{}, nil, fmt.Errorf("idempotency: reserve: %w", err)
		}

		rec, err := s.get(ctx, key, owner, route)
		if err == nil {
			return Claim{}, rec, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return Claim{}, nil, fmt.Errorf("idempotency: read: %w", err)
		}
		// The holder released the key between our two statements; try again.
	}

	return Claim{}, nil, fmt.Errorf("idempotency: reserve: key contended after %d attempts", reserveAttempts)
}

func (s *Store) get(ctx context.Context, key, owner, route string) (*Record, error) {
	var (
		rec         Record
		status      string
		respStatus  *int32
		contentType *string
	)
	err := s.db.QueryRow(ctx, getSQL, key, owner, route).Scan(
		&status, &rec.RequestHash, &respStatus, &contentType, &rec.ResponseBody)
	if err != nil {
		return nil, err //nolint:wrapcheck // Reserve wraps it and inspects pgx.ErrNoRows
	}
	rec.Status = Status(status)
	if respStatus != nil {
		rec.ResponseStatus = int(*respStatus)
	}
	if contentType != nil {
		rec.ResponseContentType = *contentType
	}

	return &rec, nil
}

// Complete stores the final response so retries replay it. It returns
// ErrLostClaim when the claim no longer owns the key.
func (s *Store) Complete(ctx context.Context, c Claim, status int, contentType string, body []byte) error {
	if status < 0 || status > math.MaxInt32 {
		return fmt.Errorf("idempotency: complete: status %d out of int32 range", status)
	}
	tag, err := s.db.Exec(ctx, completeSQL, c.Key, c.Owner, c.Route, c.token, int32(status), contentType, body)
	if err != nil {
		return fmt.Errorf("idempotency: complete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrLostClaim
	}

	return nil
}

// Release drops a pending claim, for example after a 5xx, so the next attempt
// with the key runs fresh instead of replaying a server error. It returns
// ErrLostClaim when the claim no longer owns the key.
func (s *Store) Release(ctx context.Context, c Claim) error {
	tag, err := s.db.Exec(ctx, releaseSQL, c.Key, c.Owner, c.Route, c.token)
	if err != nil {
		return fmt.Errorf("idempotency: release: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrLostClaim
	}

	return nil
}

// PruneExpired deletes records created before cutoff and reports how many.
func (s *Store) PruneExpired(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM idempotency_keys WHERE created_at < $1`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("idempotency: prune: %w", err)
	}

	return tag.RowsAffected(), nil
}

// RunCleanup prunes expired records every cfg.Interval until ctx is done. Run
// it in its own goroutine for the life of the process.
func (s *Store) RunCleanup(ctx context.Context, cfg CleanupConfig) {
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultCleanupInterval
	}
	if cfg.TTL <= 0 {
		cfg.TTL = DefaultKeyTTL
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := s.PruneExpired(ctx, time.Now().Add(-cfg.TTL)); err != nil {
				logger.ErrorContext(ctx, "idempotency cleanup failed", "error", err)
			}
		}
	}
}

// upSection returns the Up half of the embedded migration, without goose's
// annotations, so Schema and the migration cannot drift apart.
func upSection() string {
	raw, err := Migrations.ReadFile(schemaFile)
	if err != nil {
		panic("idempotency: embedded migration missing: " + err.Error())
	}
	up, _, _ := strings.Cut(string(raw), "-- +goose Down")

	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(up), "-- +goose Up")) + "\n"
}
