package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// setConfigSQL sets a custom parameter for the current transaction only.
const setConfigSQL = `SELECT set_config($1, $2, true)`

// ErrNoBatchSender is returned when a ContextDB with settings wraps a DBTX that
// cannot send a batch.
var ErrNoBatchSender = errors.New("postgres: ContextDB settings need a DBTX that implements BatchSender")

type pair struct{ name, value string }

// scopedRows closes the batch, and so ends its implicit transaction, with the rows.
type scopedRows struct {
	pgx.Rows
	br     pgx.BatchResults
	err    error
	closed bool
}

// scopedRow is the pgx.Row over a scoped query, with pgx's own QueryRow semantics.
type scopedRow struct {
	rows pgx.Rows
	err  error
}

// resolve evaluates the settings for ctx, skipping those that opt out.
func resolve(ctx context.Context, settings []Setting) []pair {
	out := make([]pair, 0, len(settings))
	for _, s := range settings {
		if name, value, ok := s(ctx); ok {
			out = append(out, pair{name, value})
		}
	}

	return out
}

// send queues the settings and then sql in one batch, which Postgres runs as a
// single implicit transaction, and returns the results positioned on sql's.
//
//nolint:ireturn // pgx's own type
func (c ContextDB) send(
	ctx context.Context,
	sql string,
	args []any,
) (pgx.BatchResults, error) {
	sender, ok := c.db.(BatchSender)
	if !ok {
		return nil, ErrNoBatchSender
	}
	set := resolve(ctx, c.settings)
	b := &pgx.Batch{}
	for _, kv := range set {
		b.Queue(setConfigSQL, kv.name, kv.value)
	}
	b.Queue(sql, args...)
	br := sender.SendBatch(ctx, b)
	for _, kv := range set {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()

			return nil, fmt.Errorf("postgres: set %s: %w", kv.name, err)
		}
	}

	return br, nil
}

func (c ContextDB) execScoped(ctx context.Context, sql string, args []any) (pgconn.CommandTag, error) {
	br, err := c.send(ctx, sql, args)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	tag, execErr := br.Exec()
	if closeErr := br.Close(); execErr == nil {
		execErr = closeErr
	}

	return tag, execErr
}

//nolint:ireturn // pgx's own type
func (c ContextDB) queryScoped(ctx context.Context, sql string, args []any) (pgx.Rows, error) {
	br, err := c.send(ctx, sql, args)
	if err != nil {
		return nil, err
	}
	rows, err := br.Query()
	if err != nil {
		_ = br.Close()

		return nil, err //nolint:wrapcheck // a pass-through
	}

	return &scopedRows{Rows: rows, br: br}, nil
}

func (r *scopedRows) Close() {
	if r.closed {
		return
	}
	r.closed = true
	r.Rows.Close()
	r.err = r.br.Close()
}

func (r *scopedRows) Err() error {
	if err := r.Rows.Err(); err != nil {
		return err //nolint:wrapcheck // a pass-through
	}

	return r.err
}

func (r *scopedRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	defer r.rows.Close()
	if !r.rows.Next() {
		if err := r.rows.Err(); err != nil {
			return err //nolint:wrapcheck // a pass-through
		}

		return pgx.ErrNoRows
	}
	if err := r.rows.Scan(dest...); err != nil {
		return err //nolint:wrapcheck // a pass-through
	}
	r.rows.Close()

	return r.rows.Err() //nolint:wrapcheck // a pass-through
}
