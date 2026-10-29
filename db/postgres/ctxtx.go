package pgkit

import (
	"context"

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
	db DBTX
}

// Transactor runs a function inside a transaction carried by the context it
// hands to that function. It implements the driver-free port
//
//	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
//
// that a domain declares where it uses it.
type Transactor struct {
	b Beginner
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

// NewContextDB wraps db, usually a *pgxpool.Pool.
func NewContextDB(db DBTX) ContextDB { return ContextDB{db: db} }

// target picks the transaction in ctx, else the wrapped DBTX.
func (c ContextDB) target(ctx context.Context) DBTX { //nolint:ireturn // either side satisfies DBTX
	if tx, ok := TxFromContext(ctx); ok {
		return tx
	}

	return c.db
}

// Exec implements DBTX.
func (c ContextDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return c.target(ctx).Exec(ctx, sql, args...) //nolint:wrapcheck // a pass-through
}

// Query implements DBTX.
//
//nolint:ireturn // pgx's own type
func (c ContextDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return c.target(ctx).Query(ctx, sql, args...) //nolint:wrapcheck // a pass-through
}

// QueryRow implements DBTX.
//
//nolint:ireturn // pgx's own type
func (c ContextDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return c.target(ctx).QueryRow(ctx, sql, args...)
}

// NewTransactor returns a Transactor that begins transactions on b.
func NewTransactor(b Beginner) *Transactor { return &Transactor{b: b} }

// WithinTx runs fn in a transaction. A call made while ctx already carries one
// joins it (no savepoint): fn runs in the same transaction and the outermost
// call commits or rolls back. Otherwise it commits when fn returns nil and rolls
// back on an error or a panic, like RunInTx.
func (t *Transactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := TxFromContext(ctx); ok {
		return fn(ctx)
	}

	return RunInTx(ctx, t.b, func(tx pgx.Tx) error {
		return fn(WithTx(ctx, tx))
	})
}
