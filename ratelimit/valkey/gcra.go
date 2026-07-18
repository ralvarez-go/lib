package valkey

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/ralvarezdev/ratelimit"
)

const gcraKeyPrefix = "ratelimit:gcra:"

// gcraScript implements GCRA (Generic Cell Rate Algorithm), which produces
// the same admit/deny decisions as the token-bucket script in limiter.go
// but tracks a single value per key — the theoretical arrival time (TAT) of
// the next conforming request — instead of a token count plus a refill
// timestamp.
//
// KEYS[1] = bucket key
// ARGV[1] = rate (requests/second)
// ARGV[2] = burst (max requests admitted in a single instant)
//
// Returns {allowed (0/1), remaining (string), retry_after seconds (string)}.
const gcraScript = `
local key = KEYS[1]
local rate = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])

local emission_interval = 1 / rate
local burst_offset = emission_interval * burst

local time = redis.call("TIME")
local now = tonumber(time[1]) + (tonumber(time[2]) / 1000000)

local tat = tonumber(redis.call("GET", key))
if tat == nil or tat < now then
	tat = now
end

local new_tat = tat + emission_interval
local allow_at = new_tat - burst_offset

if allow_at > now then
	local retry_after = allow_at - now
	return {0, "0", tostring(retry_after)}
end

local ttl = math.ceil(burst_offset + emission_interval) + 1
redis.call("SET", key, tostring(new_tat), "EX", ttl)

local remaining = math.floor((now - allow_at) / emission_interval)
if remaining > burst - 1 then
	remaining = burst - 1
end

return {1, tostring(remaining), "0"}
`

// GCRALimiter implements ratelimit.Limiter backed by Valkey using GCRA. It
// admits/denies identically to Limiter (both bound a request to Config.Rate
// with bursts up to Config.Burst) but stores one value per key instead of
// two, and its script does less arithmetic per call — prefer this over
// Limiter unless you specifically want the token-bucket implementation.
type GCRALimiter struct {
	client valkey.Client
	script *valkey.Lua
	rate   string
	burst  string
}

// NewGCRA constructs a GCRALimiter from cfg. Returns an error if cfg fails
// Validate.
func NewGCRA(client valkey.Client, cfg ratelimit.Config) (*GCRALimiter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("valkey: %w", err)
	}
	return &GCRALimiter{
		client: client,
		script: valkey.NewLuaScript(gcraScript),
		rate:   strconv.FormatFloat(cfg.Rate, 'f', -1, 64),
		burst:  strconv.Itoa(cfg.Burst),
	}, nil
}

// Allow implements ratelimit.Limiter.
func (l *GCRALimiter) Allow(ctx context.Context, key string) (ratelimit.Result, error) {
	resp := l.script.Exec(ctx, l.client, []string{gcraKeyPrefix + key}, []string{l.rate, l.burst})
	fields, err := resp.ToArray()
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: allow: %w", err)
	}

	allowed, err := fields[0].ToInt64()
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: parse allowed: %w", err)
	}
	remaining, err := fields[1].ToString()
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: parse remaining: %w", err)
	}
	remainingInt, err := strconv.Atoi(remaining)
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: parse remaining: %w", err)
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
		Remaining:  remainingInt,
		RetryAfter: time.Duration(retryAfterFloat * float64(time.Second)),
	}, nil
}
