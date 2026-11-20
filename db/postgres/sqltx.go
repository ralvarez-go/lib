package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

// SQLBeginner starts a database/sql transaction. *sql.DB and *sql.Conn both
// satisfy it.
type SQLBeginner interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

// RunInSQLTx is RunInTx for database/sql: it runs fn inside a transaction
// started with default options, commits when fn returns nil and rolls back
// when fn returns an error or panics. The panic is not recovered.
//
// The rollback is issued after ctx is canceled too: database/sql rolls a
// transaction back itself when its context ends, and the explicit Rollback
// then returns sql.ErrTxDone, which is ignored.
func RunInSQLTx(ctx context.Context, b SQLBeginner, fn func(tx *sql.Tx) error) error {
	tx, err := b.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("postgres: begin transaction: %w", err)
	}
	defer func() {
		// A no-op after Commit; the error is sql.ErrTxDone then, so it is ignored.
		_ = tx.Rollback()
	}()

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("postgres: commit transaction: %w", err)
	}

	return nil
}
