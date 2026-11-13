-- +goose Up
CREATE TABLE outbox_events (
    id              text        PRIMARY KEY,
    -- seq orders events: the relay publishes an aggregate's events by seq.
    seq             bigint      GENERATED ALWAYS AS IDENTITY UNIQUE,
    type            text        NOT NULL,
    aggregate_id    text        NOT NULL DEFAULT '',
    payload         bytea       NOT NULL,
    occurred_at     timestamptz NOT NULL,
    tries           integer     NOT NULL DEFAULT 0 CHECK (tries >= 0),
    -- Due immediately until a claim, a failed publish or a retry sets it.
    next_attempt_at timestamptz NOT NULL DEFAULT '-infinity',
    published_at    timestamptz,
    parked_at       timestamptz,
    park_reason     text        NOT NULL DEFAULT '',
    CHECK (parked_at IS NULL OR published_at IS NULL)
);

-- The relay's working set: unpublished events, per aggregate in order.
CREATE INDEX outbox_events_unpublished_idx ON outbox_events (aggregate_id, seq) WHERE published_at IS NULL;

-- Prune scans published events by age.
CREATE INDEX outbox_events_published_idx ON outbox_events (published_at) WHERE published_at IS NOT NULL;

-- +goose Down
DROP TABLE outbox_events;
