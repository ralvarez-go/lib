-- name: DeleteStaleSubscription :exec
-- Removes a subscription only while it still holds the keys the caller sent
-- to: a user who re-saved the endpoint with fresh keys in the meantime keeps
-- the new registration.
DELETE FROM push_subscriptions
 WHERE user_id = sqlc.arg(user_id)
   AND endpoint = sqlc.arg(endpoint)
   AND auth = sqlc.arg(auth)
   AND p256dh = sqlc.arg(p256dh);
