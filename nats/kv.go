package nats

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const (
	defaultKVRetries    = 3
	defaultKVBackoffMin = time.Second
	defaultKVBackoffMax = 8 * time.Second
)

// KVConfig configures a KV bucket wrapper.
type KVConfig struct {
	// Logger receives the retry and failure records. Defaults to slog.Default.
	Logger *slog.Logger
	// Retries is the number of retries after the first attempt.
	Retries int
	// BackoffMin and BackoffMax bound the exponential backoff between retries.
	BackoffMin time.Duration
	BackoffMax time.Duration
}

// withDefaults fills the zero values.
func (c KVConfig) withDefaults() KVConfig {
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
	if c.Retries == 0 {
		c.Retries = defaultKVRetries
	}
	if c.BackoffMin <= 0 {
		c.BackoffMin = defaultKVBackoffMin
	}
	if c.BackoffMax < c.BackoffMin {
		c.BackoffMax = defaultKVBackoffMax
	}

	return c
}

// KV decorates a JetStream key-value bucket with retries for transient NATS
// failures and structured logs. Callers get the retry policy once instead of
// wrapping every Get and Put.
type KV struct {
	kv  jetstream.KeyValue
	cfg KVConfig
}

// NewKV wraps kv. The bucket is not created here: the caller owns its lifecycle.
func NewKV(kv jetstream.KeyValue, cfg KVConfig) *KV {
	return &KV{kv: kv, cfg: cfg.withDefaults()}
}

// Get returns the value stored at key.
func (k *KV) Get(ctx context.Context, key string) ([]byte, error) {
	return kvRetry(ctx, k.cfg, "kv get", key, func() ([]byte, error) {
		entry, err := k.kv.Get(ctx, key)
		if err != nil {
			return nil, fmt.Errorf("get %q: %w", key, err)
		}

		return entry.Value(), nil
	})
}

// Put stores value at key.
func (k *KV) Put(ctx context.Context, key string, value []byte) error {
	_, err := kvRetry(ctx, k.cfg, "kv put", key, func() (struct{}, error) {
		if _, err := k.kv.Put(ctx, key, value); err != nil {
			return struct{}{}, fmt.Errorf("put %q: %w", key, err)
		}

		return struct{}{}, nil
	})

	return err
}

// Delete removes key.
func (k *KV) Delete(ctx context.Context, key string) error {
	_, err := kvRetry(ctx, k.cfg, "kv delete", key, func() (struct{}, error) {
		return struct{}{}, k.kv.Delete(ctx, key)
	})

	return err
}

// Keys lists the bucket's keys.
func (k *KV) Keys(ctx context.Context) ([]string, error) {
	return kvRetry(ctx, k.cfg, "kv keys", "", func() ([]string, error) {
		return k.kv.Keys(ctx)
	})
}

// retryableErrs are the transient connectivity failures worth retrying. A
// missing key, a missing bucket and a canceled context are not among them.
var retryableErrs = []error{
	nats.ErrConnectionClosed,
	nats.ErrConnectionReconnecting,
	nats.ErrTimeout,
	nats.ErrNoServers,
}

// isRetryable reports whether err is one of the transient NATS sentinels.
func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	for _, target := range retryableErrs {
		if errors.Is(err, target) {
			return true
		}
	}

	return false
}

// kvRetry runs op with exponential backoff while its error is retryable. Every
// log line and the final error carry op and, when set, key.
func kvRetry[T any](ctx context.Context, cfg KVConfig, op, key string, fn func() (T, error)) (T, error) {
	var zero T

	args := func(extra ...any) []any {
		out := append([]any{"op", op}, extra...)
		if key != "" {
			out = append(out, "key", key)
		}

		return out
	}

	backoff := cfg.BackoffMin
	for attempt := 0; attempt <= cfg.Retries; attempt++ {
		result, err := fn()
		if err == nil {
			return result, nil
		}
		if !isRetryable(err) {
			cfg.Logger.Error("kv operation failed (not retryable)", args("error", err)...)

			return zero, err
		}
		if attempt == cfg.Retries {
			cfg.Logger.Error("kv operation failed after retries",
				args("attempts", cfg.Retries+1, "error", err)...)

			return zero, fmt.Errorf("%s: %w", op, err)
		}

		cfg.Logger.Warn("kv operation failed, retrying",
			args("attempt", attempt+1, "backoff", backoff, "error", err)...)

		select {
		case <-ctx.Done():
			return zero, fmt.Errorf("%s: %w", op, ctx.Err())
		case <-time.After(backoff):
			backoff = min(time.Duration(float64(backoff)*2), cfg.BackoffMax)
		}
	}

	return zero, fmt.Errorf("%s: exhausted retries", op)
}
