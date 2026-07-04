-- name: DeleteSubscriptionByEndpoint :exec
DELETE FROM push_subscriptions WHERE endpoint = sqlc.arg(endpoint);
