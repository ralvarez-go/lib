-- name: DeleteSubscriptionsByUserID :exec
DELETE FROM push_subscriptions WHERE user_id = sqlc.arg(user_id);
