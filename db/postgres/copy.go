package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// DefaultCopyBatchSize is the number of rows per COPY statement used by
// [CopyRows] when batchSize is zero.
const DefaultCopyBatchSize = 1000

// Copier is the CopyFrom surface satisfied by *pgxpool.Pool, *pgx.Conn and pgx.Tx.
type Copier interface {
	CopyFrom(
		ctx context.Context,
		tableName pgx.Identifier,
		columnNames []string,
		rowSrc pgx.CopyFromSource,
	) (int64, error)
}

// CopyRows appends rows to table in batches of at most batchSize using
// [Copier.CopyFrom] (COPY FROM). Each batch is a separate COPY statement and
// commits independently; run the call inside a transaction if all batches must
// be atomic. COPY fires triggers but cannot express ON CONFLICT, RETURNING or
// WHERE - use INSERT ... ON CONFLICT, UNNEST or pgx.Batch when those are needed.
//
// A zero batchSize uses [DefaultCopyBatchSize]; a negative one is an error.
func CopyRows[T any](
	ctx context.Context,
	db Copier,
	table pgx.Identifier,
	columns []string,
	rows []T,
	batchSize int,
	values func(T) ([]any, error),
) (int64, error) {
	if batchSize == 0 {
		batchSize = DefaultCopyBatchSize
	}
	if batchSize < 0 {
		return 0, fmt.Errorf("postgres: copy rows: batch size %d must not be negative", batchSize)
	}
	if len(rows) == 0 {
		return 0, nil
	}

	var total int64
	for start := 0; start < len(rows); start += batchSize {
		end := min(start+batchSize, len(rows))
		chunk := rows[start:end]
		src := pgx.CopyFromSlice(len(chunk), func(i int) ([]any, error) {
			return values(chunk[i])
		})
		n, err := db.CopyFrom(ctx, table, columns, src)
		total += n
		if err != nil {
			return total, fmt.Errorf("postgres: copy rows %d-%d: %w", start+1, end, err)
		}
	}

	return total, nil
}
