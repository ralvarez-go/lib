-- name: SaveSubscription :exec
INSERT INTO push_subscriptions (id, user_id, endpoint, auth, p256dh)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(endpoint), sqlc.arg(auth), sqlc.arg(p256dh))
ON CONFLICT (endpoint) DO UPDATE SET user_id = EXCLUDED.user_id, auth = EXCLUDED.auth, p256dh = EXCLUDED.p256dh;
