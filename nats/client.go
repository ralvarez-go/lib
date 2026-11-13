package natskit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// Client is one authenticated connection with its JetStream context.
type Client struct {
	conn    *nats.Conn
	js      jetstream.JetStream
	metrics *Metrics
	locks   locks
	cfg     Config
}

// Dial opens the connection, failing fast when the server is unreachable or the
// credentials are wrong, so a misconfigured service fails at start.
func Dial(cfg Config) (*Client, error) {
	cfg = cfg.withDefaults()

	if strings.TrimSpace(cfg.URL) == "" {
		return nil, errors.New("natskit: the server URL is required")
	}
	if cfg.PasswordFile == "" {
		return nil, errors.New("natskit: the password file is required")
	}
	raw, err := os.ReadFile(cfg.PasswordFile)
	if err != nil {
		return nil, fmt.Errorf("natskit: read the password file: %w", err)
	}
	password := strings.TrimSpace(string(raw))

	inbox, err := cfg.inboxPrefix()
	if err != nil {
		return nil, err
	}

	metrics := cfg.Metrics
	if metrics == nil {
		metrics = mustPrivateMetrics()
	}

	options := []nats.Option{
		nats.Name(cfg.Name),
		nats.UserInfo(cfg.User, password),
		nats.Timeout(cfg.ConnectTimeout),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(reconnectWait),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if err != nil {
				cfg.Logger.Warn("nats disconnected", "error", err)
			}
		}),
		nats.ReconnectHandler(func(_ *nats.Conn) {
			cfg.Logger.Info("nats reconnected")
		}),
		nats.ErrorHandler(asyncErrorHandler(cfg.Logger, metrics)),
	}
	if inbox != "" {
		options = append(options, nats.CustomInboxPrefix(inbox))
	}

	conn, err := nats.Connect(cfg.URL, options...)
	if err != nil {
		return nil, fmt.Errorf("natskit: connect to %s: %w", cfg.URL, err)
	}

	js, err := jetstream.New(conn)
	if err != nil {
		conn.Close()

		return nil, fmt.Errorf("natskit: jetstream: %w", err)
	}

	return &Client{conn: conn, js: js, metrics: metrics, cfg: cfg}, nil
}

// asyncErrorHandler logs the errors the server reports on a connection outside any call. A
// permission violation is the one that matters: the server refuses the operation and the caller
// only sees a timeout, so it is counted and logged with the subject (never a payload).
func asyncErrorHandler(log *slog.Logger, metrics *Metrics) nats.ErrHandler {
	return func(_ *nats.Conn, sub *nats.Subscription, err error) {
		if errors.Is(err, nats.ErrPermissionViolation) {
			metrics.permissionViolations.Inc()
			log.Error("nats permission violation", "error", err)

			return
		}
		attrs := []any{"error", err}
		if sub != nil {
			attrs = append(attrs, "subject", sub.Subject)
		}
		log.Warn("nats async error", attrs...)
	}
}

// Close releases the connection. Call it after every consumer has returned.
func (c *Client) Close() {
	c.conn.Close()
}

// Conn is the underlying connection, for core subscriptions.
func (c *Client) Conn() *nats.Conn {
	return c.conn
}

// JetStream is the underlying JetStream context, for anything this package does
// not wrap.
func (c *Client) JetStream() jetstream.JetStream { //nolint:ireturn // the vendor interface is the point
	return c.js
}

// EnsureStream creates or updates a stream. It is idempotent and safe to call
// from every replica; a conflicting existing stream is an error.
func (c *Client) EnsureStream(ctx context.Context, cfg jetstream.StreamConfig) error {
	if _, err := c.js.CreateOrUpdateStream(ctx, cfg); err != nil {
		return fmt.Errorf("natskit: ensure stream %s: %w", cfg.Name, err)
	}

	return nil
}

// EnsureConsumer creates or updates a durable consumer on a stream and returns
// it. It is idempotent and safe to call from every replica.
func (c *Client) EnsureConsumer( //nolint:ireturn // the vendor interface is the point
	ctx context.Context,
	stream string,
	cfg jetstream.ConsumerConfig,
) (jetstream.Consumer, error) {
	consumer, err := c.js.CreateOrUpdateConsumer(ctx, stream, cfg)
	if err != nil {
		return nil, fmt.Errorf("natskit: ensure consumer %s: %w", cfg.Durable, err)
	}

	return consumer, nil
}

// Pending reads a consumer's backlog, refreshes the pending gauges under lane
// and returns the number of messages waiting for the consumer.
//
// It reads the backlog through a fresh handle of the same consumer, never
// through consumer.Info. The vendor handle caches its info in a field it writes
// in Info and reads in Messages without a lock, so calling Info on the handle a
// Consume loop reopens its iterator on is a data race. The handle passed in is
// only asked for its stream and consumer names, which are fixed once it exists.
func (c *Client) Pending(ctx context.Context, consumer jetstream.Consumer, lane string) (uint64, error) {
	named := consumer.CachedInfo()
	if named == nil {
		return 0, errors.New("natskit: consumer info: the consumer has no cached info")
	}
	fresh, err := c.js.Consumer(ctx, named.Stream, named.Name)
	if err != nil {
		return 0, fmt.Errorf("natskit: consumer info: %w", err)
	}
	info := fresh.CachedInfo()
	c.metrics.pending.WithLabelValues(lane).Set(float64(info.NumPending))
	c.metrics.ackPending.WithLabelValues(lane).Set(float64(info.NumAckPending))

	return info.NumPending, nil
}
