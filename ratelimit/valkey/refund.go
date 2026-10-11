package valkey

import (
	"context"
	"fmt"

	"github.com/valkey-io/valkey-go"
)

// refundScript gives one token back to a bucket, capped at burst.
//
// KEYS[1] = bucket key
// ARGV[1] = burst (bucket capacity)
//
// Returns 1 when a token was returned, 0 when the bucket does not exist (it
// expired, so it is already full).
const refundScript = `
local tokens = tonumber(redis.call("HGET", KEYS[1], "tokens"))
if tokens == nil then
	return 0
end
redis.call("HSET", KEYS[1], "tokens", tostring(math.min(tonumber(ARGV[1]), tokens + 1)))
return 1
`

// gcraRefundScript gives one request back by moving the theoretical arrival
// time one emission interval earlier. A TAT that is no longer in the future
// means the bucket is full again, so the key is dropped.
//
// KEYS[1] = bucket key
// ARGV[1] = rate (requests/second)
//
// Returns 1 when a request was returned, 0 when the key does not exist.
const gcraRefundScript = `
local tat = tonumber(redis.call("GET", KEYS[1]))
if tat == nil then
	return 0
end

local time = redis.call("TIME")
local now = tonumber(time[1]) + (tonumber(time[2]) / 1000000)

local new_tat = tat - 1 / tonumber(ARGV[1])
if new_tat <= now then
	redis.call("DEL", KEYS[1])
else
	redis.call("SET", KEYS[1], tostring(new_tat), "KEEPTTL")
end
return 1
`

// execRefund runs a refund script and reports a transport or script failure.
func execRefund(
	ctx context.Context,
	client valkey.Client,
	script *valkey.Lua,
	key, arg string,
) error {
	if err := script.Exec(ctx, client, []string{key}, []string{arg}).Error(); err != nil {
		return fmt.Errorf("valkey: refund: %w", err)
	}
	return nil
}

// Refund implements ratelimit.Refunder.
func (l *Limiter) Refund(ctx context.Context, key string) error {
	return execRefund(ctx, l.client, l.refund, keyPrefix+key, l.burst)
}

// Refund implements ratelimit.Refunder.
func (l *GCRALimiter) Refund(ctx context.Context, key string) error {
	return execRefund(ctx, l.client, l.refund, gcraKeyPrefix+key, l.rate)
}
