package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"go.ralva.dev/lib/db/postgres"

	"go.ralva.dev/lib/outbox"
)

const (
	putSQL = `
INSERT INTO outbox_jobs (id, topic, payload)
SELECT id, topic, payload
FROM unnest($1::text[], $2::text[], $3::bytea[]) WITH ORDINALITY AS t(id, topic, payload, ord)
ORDER BY ord
ON CONFLICT (id) DO NOTHING`

	// The due jobs are locked with SKIP LOCKED so several workers claim without waiting on
	// each other, then leased and stamped with a fresh token. A null topic claims every topic.
	claimJobsSQL = `
WITH due AS (
    SELECT id FROM outbox_jobs
    WHERE finished_at IS NULL
      AND next_attempt_at <= $1::timestamptz
      AND ($2::text IS NULL OR topic = $2::text)
    ORDER BY next_attempt_at, seq
    LIMIT $3
    FOR UPDATE SKIP LOCKED
)
UPDATE outbox_jobs j
SET next_attempt_at = $1::timestamptz + make_interval(secs => $4::float8),
    lease_token = gen_random_uuid()::text
FROM due
WHERE j.id = due.id
RETURNING j.id, j.seq, j.topic, j.payload, j.attempts, j.lease_token`

	// The token is consumed, so a duplicate or stale handover matches nothing.
	acquireSQL = `
UPDATE outbox_jobs
SET lease_token = NULL, next_attempt_at = $3::timestamptz + make_interval(secs => $4::float8)
WHERE id = $1 AND lease_token = $2 AND finished_at IS NULL
RETURNING id, topic, payload, attempts`

	finishSQL = `
UPDATE outbox_jobs
SET finished_at = $3, failed = $4, attempts = $2, lease_token = NULL
WHERE id = $1 AND finished_at IS NULL`

	rescheduleJobSQL = `
UPDATE outbox_jobs
SET attempts = $2, next_attempt_at = $3, lease_token = NULL
WHERE id = $1 AND finished_at IS NULL`

	deferSQL = `
UPDATE outbox_jobs
SET next_attempt_at = $2, lease_token = NULL
WHERE id = $1 AND finished_at IS NULL`

	attemptSQL = `
INSERT INTO outbox_job_attempts (job_id, n, started_at, took, reason, outcome)
VALUES ($1, $2, $3, make_interval(secs => $4::float8), $5, $6)
ON CONFLICT (job_id, n) DO UPDATE
SET started_at = EXCLUDED.started_at, took = EXCLUDED.took, reason = EXCLUDED.reason, outcome = EXCLUDED.outcome`

	pruneJobsSQL = `
DELETE FROM outbox_jobs
WHERE id IN (SELECT id FROM outbox_jobs WHERE finished_at < $1 ORDER BY finished_at, seq LIMIT $2)`
)

var (
	_ outbox.Queue    = (*Queue)(nil)
	_ outbox.Producer = (*Queue)(nil)
)

// Queue implements outbox.Queue and outbox.Producer over Postgres.
type Queue struct {
	db postgres.DBTX
	tx outbox.Transactor
}

// NewQueue returns a queue over db, usually a *pgxpool.Pool wrapped in postgres.NewContextDB.
// Finish and Reschedule write the job and its attempt row in one transaction opened with
// tx, which is usually the postgres.Transactor the consumer wires everywhere else.
func NewQueue(db postgres.DBTX, tx outbox.Transactor) *Queue {
	return &Queue{db: db, tx: tx}
}

// Put inserts the jobs in the transaction carried by ctx, or fails with outbox.ErrNotInTx.
func (q *Queue) Put(ctx context.Context, jobs ...outbox.Job) error {
	tx, ok := postgres.TxFromContext(ctx)
	if !ok {
		return outbox.ErrNotInTx
	}
	if len(jobs) == 0 {
		return nil
	}

	ids := make([]string, len(jobs))
	topics := make([]string, len(jobs))
	payloads := make([][]byte, len(jobs))
	for i, j := range jobs {
		ids[i], topics[i], payloads[i] = j.ID, j.Topic, j.Payload
		if payloads[i] == nil {
			payloads[i] = []byte{}
		}
	}
	if _, err := tx.Exec(ctx, putSQL, ids, topics, payloads); err != nil {
		return fmt.Errorf("outbox: put: %w", err)
	}

	return nil
}

// Claim implements outbox.Queue.
func (q *Queue) Claim(
	ctx context.Context,
	now time.Time,
	topic string,
	limit int,
	lease time.Duration,
) ([]outbox.Job, error) {
	var topicArg *string
	if topic != "" {
		topicArg = &topic
	}
	rows, err := q.db.Query(ctx, claimJobsSQL, now, topicArg, limit, lease.Seconds())
	if err != nil {
		return nil, fmt.Errorf("outbox: claim jobs: %w", err)
	}
	type claimed struct {
		job outbox.Job
		seq int64
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (claimed, error) {
		var c claimed
		if err := row.Scan(&c.job.ID, &c.seq, &c.job.Topic, &c.job.Payload, &c.job.Attempts, &c.job.Token); err != nil {
			return c, fmt.Errorf("scan: %w", err)
		}

		return c, nil
	})
	if err != nil {
		return nil, fmt.Errorf("outbox: claim jobs: %w", err)
	}

	// RETURNING has no order; oldest first is part of the contract.
	sortClaimed := func(a, b claimed) int { return int(a.seq - b.seq) }
	slices.SortFunc(got, sortClaimed)
	jobs := make([]outbox.Job, len(got))
	for i, c := range got {
		jobs[i] = c.job
	}

	return jobs, nil
}

// Acquire implements outbox.Queue.
func (q *Queue) Acquire(
	ctx context.Context,
	id, token string,
	now time.Time,
	lease time.Duration,
) (outbox.Job, bool, error) {
	var job outbox.Job
	err := q.db.QueryRow(ctx, acquireSQL, id, token, now, lease.Seconds()).
		Scan(&job.ID, &job.Topic, &job.Payload, &job.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return outbox.Job{}, false, nil
	}
	if err != nil {
		return outbox.Job{}, false, fmt.Errorf("outbox: acquire: %w", err)
	}

	return job, true, nil
}

// Finish implements outbox.Queue.
func (q *Queue) Finish(ctx context.Context, id string, outcome outbox.Outcome, attempts int, rec outbox.Record) error {
	label := "done"
	if outcome == outbox.Failed {
		label = "failed"
	}

	return q.tx.WithinTx(ctx, func(ctx context.Context) error { //nolint:wrapcheck // the callback names its operations
		tag, err := q.db.Exec(ctx, finishSQL, id, attempts, rec.StartedAt.Add(rec.Took), outcome == outbox.Failed)
		if err != nil {
			return fmt.Errorf("outbox: finish: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return outbox.ErrNotFound
		}

		return q.record(ctx, id, attempts, rec, label)
	})
}

// Reschedule implements outbox.Queue.
func (q *Queue) Reschedule(ctx context.Context, id string, attempts int, next time.Time, rec outbox.Record) error {
	return q.tx.WithinTx(ctx, func(ctx context.Context) error { //nolint:wrapcheck // the callback names its operations
		tag, err := q.db.Exec(ctx, rescheduleJobSQL, id, attempts, next)
		if err != nil {
			return fmt.Errorf("outbox: reschedule job: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return outbox.ErrNotFound
		}

		return q.record(ctx, id, attempts, rec, "rescheduled")
	})
}

// Defer implements outbox.Queue.
func (q *Queue) Defer(ctx context.Context, id string, next time.Time) error {
	tag, err := q.db.Exec(ctx, deferSQL, id, next)
	if err != nil {
		return fmt.Errorf("outbox: defer: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return outbox.ErrNotFound
	}

	return nil
}

// Prune implements outbox.Queue.
func (q *Queue) Prune(ctx context.Context, before time.Time, limit int) (int, error) {
	tag, err := q.db.Exec(ctx, pruneJobsSQL, before, limit)
	if err != nil {
		return 0, fmt.Errorf("outbox: prune jobs: %w", err)
	}

	return int(tag.RowsAffected()), nil
}

// record writes the attempt row inside the settlement's transaction.
func (q *Queue) record(ctx context.Context, id string, n int, rec outbox.Record, outcome string) error {
	if _, err := q.db.Exec(ctx, attemptSQL, id, n, rec.StartedAt, rec.Took.Seconds(), rec.Reason, outcome); err != nil {
		return fmt.Errorf("outbox: record attempt: %w", err)
	}

	return nil
}
