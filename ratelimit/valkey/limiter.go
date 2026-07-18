// Package valkey implements ratelimit.Limiter backed by Valkey. A Lua
// script performs the token-bucket read-refill-spend cycle atomically in a
// single round trip, so concurrent callers across many instances never
// race on the same key. Time comes from the Valkey server's own TIME
// command rather than the caller's clock, so clock skew between app
// instances can't desynchronize a bucket.
package valkey

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/ralvarezdev/ratelimit"
)

const keyPrefix = "ratelimit:"

// tokenBucketScript performs one token-bucket check-and-spend atomically.
//
// KEYS[1] = bucket key
// ARGV[1] = rate (tokens/second)
// ARGV[2] = burst (bucket capacity)
//
// Returns {allowed (0/1), tokens remaining (string), retry_after seconds (string)}.
const tokenBucketScript = `
local key = KEYS[1]
local rate = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])

local time = redis.call("TIME")
local now = tonumber(time[1]) + (tonumber(time[2]) / 1000000)

local bucket = redis.call("HMGET", key, "tokens", "ts")
local tokens = tonumber(bucket[1])
local ts = tonumber(bucket[2])
if tokens == nil then
	tokens = burst
	ts = now
end

local elapsed = math.max(0, now - ts)
tokens = math.min(burst, tokens + elapsed * rate)

local allowed = 0
local retry_after = 0
if tokens >= 1 then
	allowed = 1
	tokens = tokens - 1
else
	retry_after = (1 - tokens) / rate
end

local ttl = math.ceil(burst / rate) + 1
redis.call("HSET", key, "tokens", tostring(tokens), "ts", tostring(now))
redis.call("EXPIRE", key, ttl)

return {allowed, tostring(tokens), tostring(retry_after)}
`

// Limiter implements ratelimit.Limiter backed by Valkey, sharing rate-limit
// state across every process that points at the same instance.
type Limiter struct {
	client valkey.Client
	script *valkey.Lua
	rate   string
	burst  string
}

// New constructs a Limiter from cfg. Returns an error if cfg fails
// Validate.
func New(client valkey.Client, cfg ratelimit.Config) (*Limiter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("valkey: %w", err)
	}
	return &Limiter{
		client: client,
		script: valkey.NewLuaScript(tokenBucketScript),
		rate:   strconv.FormatFloat(cfg.Rate, 'f', -1, 64),
		burst:  strconv.Itoa(cfg.Burst),
	}, nil
}

// Allow implements ratelimit.Limiter.
func (l *Limiter) Allow(ctx context.Context, key string) (ratelimit.Result, error) {
	resp := l.script.Exec(ctx, l.client, []string{keyPrefix + key}, []string{l.rate, l.burst})
	fields, err := resp.ToArray()
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: allow: %w", err)
	}

	allowed, err := fields[0].ToInt64()
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: parse allowed: %w", err)
	}
	tokens, err := fields[1].ToString()
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: parse tokens: %w", err)
	}
	tokensFloat, err := strconv.ParseFloat(tokens, 64)
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: parse tokens: %w", err)
	}
	retryAfter, err := fields[2].ToString()
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: parse retry_after: %w", err)
	}
	retryAfterFloat, err := strconv.ParseFloat(retryAfter, 64)
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: parse retry_after: %w", err)
	}

	return ratelimit.Result{
		Allowed:    allowed == 1,
		Remaining:  int(math.Max(0, tokensFloat)),
		RetryAfter: time.Duration(retryAfterFloat * float64(time.Second)),
	}, nil
}
