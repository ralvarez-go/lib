-- name: FindSubscriptionsByUserID :many
SELECT id, user_id, endpoint, auth, p256dh, created_at, user_agent, expires_at
  FROM push_subscriptions
 WHERE user_id = sqlc.arg(user_id)
 ORDER BY created_at;
