-- name: FindSubscriptionOwner :one
SELECT user_id FROM push_subscriptions WHERE endpoint = sqlc.arg(endpoint);
