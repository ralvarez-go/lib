package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type txKey struct{}

// DBTX is the query surface a sqlc-generated Queries needs (sql_package pgx/v5).
// *pgxpool.Pool, *pgx.Conn, pgx.Tx and ContextDB all satisfy it.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ContextDB runs each query on the transaction in the context when there is one
// and on the underlying DBTX otherwise. A sqlc Queries built over it joins any
// transaction opened by Transactor.WithinTx with no per-method change.
type ContextDB struct {
	db       DBTX
	settings []Setting
}

// Setting names a transaction-local database setting (a custom parameter such as
// "app.pool_id") and the value to give it for the call carried by ctx. ok=false
// skips the setting for that call. A policy that reads it, such as row-level
// security on current_setting('app.pool_id', true), sees it only inside the
// transaction that set it, so a pooled connection carries nothing over.
type Setting func(ctx context.Context) (name, value string, ok bool)

// BatchSender is what ContextDB needs from its DBTX to run a call outside a
// transaction together with its settings in one round trip. *pgxpool.Pool and
// *pgx.Conn satisfy it.
type BatchSender interface {
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

// Transactor runs a function inside a transaction carried by the context it
// hands to that function. It implements the driver-free port
//
//	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
//
// that a domain declares where it uses it.
type Transactor struct {
	b        Beginner
	settings []Setting
}

// WithTx returns ctx carrying tx. ContextDB sends the queries made with the
// returned context through tx. Hand it only to the code that runs inside the
// transaction: a transaction is bound to one connection and must not reach a
// goroutine that outlives it.
func WithTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

// TxFromContext returns the transaction carried by ctx, if any.
func TxFromContext(ctx context.Context) (pgx.Tx, bool) { //nolint:ireturn // pgx exposes no concrete Tx type
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)

	return tx, ok
}

// NewContextDB wraps db, usually a *pgxpool.Pool. With settings, a call made
// outside a transaction runs in an implicit one that applies them first, in the
// same round trip (db must then be a BatchSender); a call inside a transaction
// relies on Transactor.WithinTx having applied them when it began.
func NewContextDB(db DBTX, settings ...Setting) ContextDB {
	return ContextDB{db: db, settings: settings}
}

// Exec implements DBTX.
func (c ContextDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if tx, ok := TxFromContext(ctx); ok {
		return tx.Exec(ctx, sql, args...) //nolint:wrapcheck // a pass-through
	}
	if len(c.settings) == 0 {
		return c.db.Exec(ctx, sql, args...) //nolint:wrapcheck // a pass-through
	}

	return c.execScoped(ctx, sql, args)
}

// Query implements DBTX.
//
//nolint:ireturn // pgx's own type
func (c ContextDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if tx, ok := TxFromContext(ctx); ok {
		return tx.Query(ctx, sql, args...) //nolint:wrapcheck // a pass-through
	}
	if len(c.settings) == 0 {
		return c.db.Query(ctx, sql, args...) //nolint:wrapcheck // a pass-through
	}

	return c.queryScoped(ctx, sql, args)
}

// QueryRow implements DBTX.
//
//nolint:ireturn // pgx's own type
func (c ContextDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if tx, ok := TxFromContext(ctx); ok {
		return tx.QueryRow(ctx, sql, args...)
	}
	if len(c.settings) == 0 {
		return c.db.QueryRow(ctx, sql, args...)
	}
	rows, err := c.queryScoped(ctx, sql, args)

	return &scopedRow{rows: rows, err: err}
}

// NewTransactor returns a Transactor that begins transactions on b and applies
// settings, transaction-local, right after each Begin.
func NewTransactor(b Beginner, settings ...Setting) *Transactor {
	return &Transactor{b: b, settings: settings}
}

// WithinTx runs fn in a transaction. A call made while ctx already carries one
// joins it (no savepoint): fn runs in the same transaction and the outermost
// call commits or rolls back. Otherwise it commits when fn returns nil and rolls
// back on an error or a panic, like RunInTx.
func (t *Transactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := TxFromContext(ctx); ok {
		return fn(ctx)
	}

	return RunInTx(ctx, t.b, func(tx pgx.Tx) error {
		for _, kv := range resolve(ctx, t.settings) {
			if _, err := tx.Exec(ctx, setConfigSQL, kv.name, kv.value); err != nil {
				return fmt.Errorf("postgres: set %s: %w", kv.name, err)
			}
		}

		return fn(WithTx(ctx, tx))
	})
}
