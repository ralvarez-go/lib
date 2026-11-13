-- +goose Up
CREATE TABLE push_subscriptions (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL,
    endpoint   text        NOT NULL UNIQUE,
    auth       text        NOT NULL,
    p256dh     text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX push_subscriptions_user_idx ON push_subscriptions (user_id);

-- +goose Down
DROP INDEX IF EXISTS push_subscriptions_user_idx;
DROP TABLE IF EXISTS push_subscriptions;
