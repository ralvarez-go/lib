-- name: SaveSubscription :exec
-- The endpoint is the identity of a browser registration, so a conflict means
-- the same browser subscribed again, possibly after a different user logged
-- in: the newest save takes ownership of the row and replaces its keys and
-- metadata (an unset user_agent / expires_at clears the stored value).
INSERT INTO push_subscriptions (id, user_id, endpoint, auth, p256dh, user_agent, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(endpoint), sqlc.arg(auth), sqlc.arg(p256dh), sqlc.narg(user_agent), sqlc.narg(expires_at))
ON CONFLICT (endpoint) DO UPDATE SET
    user_id    = EXCLUDED.user_id,
    auth       = EXCLUDED.auth,
    p256dh     = EXCLUDED.p256dh,
    user_agent = EXCLUDED.user_agent,
    expires_at = EXCLUDED.expires_at;
