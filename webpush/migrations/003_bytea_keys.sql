-- +goose Up
-- auth and p256dh hold base64url-encoded (RFC 4648 §5, unpadded) binary
-- keys; store the raw bytes instead of the encoded text.
ALTER TABLE push_subscriptions
    ALTER COLUMN auth TYPE bytea USING decode(
        translate(auth, '-_', '+/') || repeat('=', (4 - length(auth) % 4) % 4),
        'base64'
    ),
    ALTER COLUMN p256dh TYPE bytea USING decode(
        translate(p256dh, '-_', '+/') || repeat('=', (4 - length(p256dh) % 4) % 4),
        'base64'
    );

-- +goose Down
ALTER TABLE push_subscriptions
    ALTER COLUMN auth TYPE text USING rtrim(translate(replace(encode(auth, 'base64'), E'\n', ''), '+/', '-_'), '='),
    ALTER COLUMN p256dh TYPE text USING rtrim(translate(replace(encode(p256dh, 'base64'), E'\n', ''), '+/', '-_'), '=');
