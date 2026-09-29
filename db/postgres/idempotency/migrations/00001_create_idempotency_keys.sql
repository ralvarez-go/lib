-- +goose Up
-- Idempotency records, scoped per (idempotency_key, owner, route): the same key
-- from two owners, or reused on two routes, must not collide. token fences a
-- claim so a slow request cannot overwrite the request that replaced it.
CREATE TABLE IF NOT EXISTS idempotency_keys (
    idempotency_key       text        NOT NULL,
    owner                 text        NOT NULL,
    route                 text        NOT NULL,
    request_hash          text        NOT NULL,
    token                 text        NOT NULL,
    status                text        NOT NULL DEFAULT 'pending'
                          CHECK (status IN ('pending', 'completed')),
    response_status       integer,
    response_content_type text,
    response_body         bytea,
    created_at            timestamptz NOT NULL DEFAULT now(),
    completed_at          timestamptz,
    PRIMARY KEY (idempotency_key, owner, route)
);

CREATE INDEX IF NOT EXISTS idempotency_keys_created_idx ON idempotency_keys (created_at);

-- +goose Down
DROP TABLE IF EXISTS idempotency_keys;
