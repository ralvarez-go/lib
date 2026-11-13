-- +goose Up
-- Requires PostgreSQL 18+ for the built-in uuidv7() function.
ALTER TABLE push_subscriptions ALTER COLUMN id SET DEFAULT uuidv7();

-- +goose Down
ALTER TABLE push_subscriptions ALTER COLUMN id DROP DEFAULT;
