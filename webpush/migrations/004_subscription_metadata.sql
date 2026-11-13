-- +goose Up
-- Optional device metadata: the registering browser's User-Agent and the
-- subscription's expirationTime. NULL means the client did not provide one.
ALTER TABLE push_subscriptions
    ADD COLUMN user_agent text,
    ADD COLUMN expires_at timestamptz;

-- +goose Down
ALTER TABLE push_subscriptions
    DROP COLUMN IF EXISTS expires_at,
    DROP COLUMN IF EXISTS user_agent;
