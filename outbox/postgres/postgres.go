// Package postgres is the Postgres outbox adapter over pgx.
//
// Apply [Migrations] with go.ralva.dev/lib/db/postgres/migrate (directory [MigrationsDir],
// version table [SchemaVersionTable]), then wire one postgres.Transactor into both
// the use cases and the kit: an Append made inside WithinTx commits or rolls back
// with the rest of the transaction.
//
// Events of one aggregate are published in seq order, which is insert order. If
// two transactions can append for the same aggregate at once, the caller must
// serialize them (a row lock on the aggregate), as it must to keep its own state
// consistent.
package postgres

import (
	"context"
	"embed"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"go.ralva.dev/lib/db/postgres"

	"go.ralva.dev/lib/outbox"
)

const (
	// MigrationsDir is the directory of [Migrations] that holds the goose files.
	MigrationsDir = "migrations"
	// SchemaVersionTable is the goose version table, so the kit's history stays
	// apart from the consumer's.
	SchemaVersionTable = "outbox_schema_version"
)

const (
	appendSQL = `
INSERT INTO outbox_events (id, type, aggregate_id, payload, occurred_at)
SELECT id, type, aggregate_id, payload, occurred_at
FROM unnest($1::text[], $2::text[], $3::text[], $4::bytea[], $5::timestamptz[])
     WITH ORDINALITY AS t(id, type, aggregate_id, payload, occurred_at, ord)
ORDER BY ord
ON CONFLICT (id) DO NOTHING`

	// heads is the first unpublished event of each aggregate (every event of an
	// event without one). Only a head that is due and not parked is claimable, so an
	// aggregate's events go out one at a time, in order. The outer WHERE repeats the
	// conditions on the locked row so a relay that lost the race skips what the
	// winner already leased.
	claimSQL = `
WITH heads AS (
    SELECT DISTINCT ON (CASE WHEN aggregate_id = '' THEN 'e:' || id ELSE 'a:' || aggregate_id END)
           id, seq, next_attempt_at, parked_at
    FROM outbox_events
    WHERE published_at IS NULL
    ORDER BY CASE WHEN aggregate_id = '' THEN 'e:' || id ELSE 'a:' || aggregate_id END, seq
), due AS (
    SELECT id FROM heads
    WHERE parked_at IS NULL AND next_attempt_at <= $1::timestamptz
    ORDER BY seq
    LIMIT $2
), locked AS (
    SELECT e.id FROM outbox_events e JOIN due USING (id)
    WHERE e.published_at IS NULL AND e.parked_at IS NULL AND e.next_attempt_at <= $1::timestamptz
    ORDER BY e.seq
    FOR UPDATE OF e SKIP LOCKED
)
UPDATE outbox_events e
SET next_attempt_at = $1::timestamptz + make_interval(secs => $3::float8)
FROM locked
WHERE e.id = locked.id
RETURNING e.id, e.seq, e.type, e.aggregate_id, e.payload, e.occurred_at, e.tries`

	markPublishedSQL = `UPDATE outbox_events SET published_at = $2 WHERE id = $1`
	rescheduleSQL    = `UPDATE outbox_events SET next_attempt_at = $2, tries = tries + 1 WHERE id = $1`
	parkSQL          = `UPDATE outbox_events SET parked_at = $2, park_reason = $3, tries = tries + 1 WHERE id = $1`
	retryParkedSQL   = `
UPDATE outbox_events SET parked_at = NULL, park_reason = '', tries = 0, next_attempt_at = $2
WHERE id = $1 AND parked_at IS NOT NULL AND published_at IS NULL`

	parkedSQL = `
SELECT id, type, aggregate_id, payload, occurred_at, tries, parked_at, park_reason
FROM outbox_events
WHERE parked_at IS NOT NULL AND published_at IS NULL
ORDER BY parked_at, seq
LIMIT $1`

	backlogSQL = `
SELECT count(*) FILTER (WHERE parked_at IS NULL),
       count(*) FILTER (WHERE parked_at IS NOT NULL),
       min(occurred_at) FILTER (WHERE parked_at IS NULL)
FROM outbox_events
WHERE published_at IS NULL`

	pruneSQL = `
DELETE FROM outbox_events
WHERE id IN (SELECT id FROM outbox_events WHERE published_at < $1 ORDER BY published_at, seq LIMIT $2)`
)

// Migrations holds the goose migrations that create the outbox table.
//
//go:embed migrations/*.sql
var Migrations embed.FS

var (
	_ outbox.Store  = (*Store)(nil)
	_ outbox.Writer = (*Store)(nil)
)

// Store implements outbox.Store and outbox.Writer over Postgres.
type Store struct {
	db postgres.DBTX
}

// New returns a store over db, usually a *pgxpool.Pool.
func New(db postgres.DBTX) *Store {
	return &Store{db: db}
}

// Append inserts the events in the transaction carried by ctx (see postgres.WithTx),
// or fails with outbox.ErrNotInTx. An id that already exists is left alone.
func (s *Store) Append(ctx context.Context, events ...outbox.Event) error {
	tx, ok := postgres.TxFromContext(ctx)
	if !ok {
		return outbox.ErrNotInTx
	}
	if len(events) == 0 {
		return nil
	}

	ids := make([]string, len(events))
	types := make([]string, len(events))
	aggregates := make([]string, len(events))
	payloads := make([][]byte, len(events))
	occurred := make([]time.Time, len(events))
	for i, e := range events {
		ids[i], types[i], aggregates[i], occurred[i] = e.ID, e.Type, e.AggregateID, e.OccurredAt
		payloads[i] = e.Payload
		if payloads[i] == nil {
			payloads[i] = []byte{}
		}
	}
	if _, err := tx.Exec(ctx, appendSQL, ids, types, aggregates, payloads, occurred); err != nil {
		return fmt.Errorf("outbox: append: %w", err)
	}

	return nil
}

// Claim implements outbox.Store.
func (s *Store) Claim(ctx context.Context, now time.Time, limit int, lease time.Duration) ([]outbox.Event, error) {
	rows, err := s.db.Query(ctx, claimSQL, now, limit, lease.Seconds())
	if err != nil {
		return nil, fmt.Errorf("outbox: claim: %w", err)
	}
	type claimed struct {
		event outbox.Event
		seq   int64
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (claimed, error) {
		var c claimed
		err := row.Scan(&c.event.ID, &c.seq, &c.event.Type, &c.event.AggregateID,
			&c.event.Payload, &c.event.OccurredAt, &c.event.Tries)

		if err != nil {
			return c, fmt.Errorf("scan: %w", err)
		}

		return c, nil
	})
	if err != nil {
		return nil, fmt.Errorf("outbox: claim: %w", err)
	}

	// RETURNING has no order; oldest first is part of the contract.
	slices.SortFunc(got, func(a, b claimed) int { return int(a.seq - b.seq) })
	events := make([]outbox.Event, len(got))
	for i, c := range got {
		events[i] = c.event
		events[i].OccurredAt = events[i].OccurredAt.UTC()
	}

	return events, nil
}

// MarkPublished implements outbox.Store.
func (s *Store) MarkPublished(ctx context.Context, id string, now time.Time) error {
	return s.settle(ctx, markPublishedSQL, id, now)
}

// Reschedule implements outbox.Store.
func (s *Store) Reschedule(ctx context.Context, id string, next time.Time) error {
	return s.settle(ctx, rescheduleSQL, id, next)
}

// Park implements outbox.Store.
func (s *Store) Park(ctx context.Context, id string, at time.Time, reason string) error {
	return s.settle(ctx, parkSQL, id, at, reason)
}

// Parked implements outbox.Store.
func (s *Store) Parked(ctx context.Context, limit int) ([]outbox.ParkedEvent, error) {
	rows, err := s.db.Query(ctx, parkedSQL, limit)
	if err != nil {
		return nil, fmt.Errorf("outbox: parked: %w", err)
	}
	parked, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (outbox.ParkedEvent, error) {
		var p outbox.ParkedEvent
		err := row.Scan(&p.ID, &p.Type, &p.AggregateID, &p.Payload, &p.OccurredAt, &p.Tries, &p.ParkedAt, &p.Reason)
		if err != nil {
			return p, fmt.Errorf("scan: %w", err)
		}
		p.OccurredAt, p.ParkedAt = p.OccurredAt.UTC(), p.ParkedAt.UTC()

		return p, nil
	})
	if err != nil {
		return nil, fmt.Errorf("outbox: parked: %w", err)
	}

	return parked, nil
}

// RetryParked implements outbox.Store.
func (s *Store) RetryParked(ctx context.Context, id string, now time.Time) (bool, error) {
	tag, err := s.db.Exec(ctx, retryParkedSQL, id, now)
	if err != nil {
		return false, fmt.Errorf("outbox: retry parked: %w", err)
	}

	return tag.RowsAffected() > 0, nil
}

// Backlog implements outbox.Store.
func (s *Store) Backlog(ctx context.Context) (outbox.Backlog, error) {
	var (
		b      outbox.Backlog
		oldest *time.Time
	)
	if err := s.db.QueryRow(ctx, backlogSQL).Scan(&b.Unpublished, &b.Parked, &oldest); err != nil {
		return outbox.Backlog{}, fmt.Errorf("outbox: backlog: %w", err)
	}
	if oldest != nil {
		b.Oldest = oldest.UTC()
	}

	return b, nil
}

// Prune implements outbox.Store.
func (s *Store) Prune(ctx context.Context, before time.Time, limit int) (int, error) {
	tag, err := s.db.Exec(ctx, pruneSQL, before, limit)
	if err != nil {
		return 0, fmt.Errorf("outbox: prune: %w", err)
	}

	return int(tag.RowsAffected()), nil
}

// settle runs an UPDATE by id and reports outbox.ErrNotFound when no row matched.
func (s *Store) settle(ctx context.Context, sql, id string, args ...any) error {
	tag, err := s.db.Exec(ctx, sql, append([]any{id}, args...)...)
	if err != nil {
		return fmt.Errorf("outbox: settle: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return outbox.ErrNotFound
	}

	return nil
}
