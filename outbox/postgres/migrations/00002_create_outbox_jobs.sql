-- +goose Up
CREATE TABLE outbox_jobs (
    id              text        PRIMARY KEY,
    -- seq keeps insertion order among jobs that fall due together.
    seq             bigint      GENERATED ALWAYS AS IDENTITY UNIQUE,
    topic           text        NOT NULL,
    payload         bytea       NOT NULL,
    attempts        integer     NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    -- Due immediately until a claim, a reschedule or a deferral sets it.
    next_attempt_at timestamptz NOT NULL DEFAULT '-infinity',
    -- The capability Acquire checks: stamped by a claim, consumed by an acquire.
    lease_token     text,
    finished_at     timestamptz,
    failed          boolean     NOT NULL DEFAULT false,
    CHECK (NOT failed OR finished_at IS NOT NULL)
);

-- The workers' working set: pending jobs by due time, optionally per topic.
CREATE INDEX outbox_jobs_pending_idx ON outbox_jobs (topic, next_attempt_at, seq) WHERE finished_at IS NULL;
CREATE INDEX outbox_jobs_due_idx ON outbox_jobs (next_attempt_at, seq) WHERE finished_at IS NULL;

-- Prune scans settled jobs by age.
CREATE INDEX outbox_jobs_finished_idx ON outbox_jobs (finished_at) WHERE finished_at IS NOT NULL;

-- One row per settled or rescheduled attempt, written in the outcome's transaction.
CREATE TABLE outbox_job_attempts (
    job_id     text        NOT NULL REFERENCES outbox_jobs (id) ON DELETE CASCADE,
    n          integer     NOT NULL,
    started_at timestamptz NOT NULL,
    took       interval    NOT NULL,
    reason     text        NOT NULL DEFAULT '',
    outcome    text        NOT NULL CHECK (outcome IN ('done', 'failed', 'rescheduled')),
    PRIMARY KEY (job_id, n)
);

-- +goose Down
DROP TABLE outbox_job_attempts;
DROP TABLE outbox_jobs;
