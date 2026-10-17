package natskit

import (
	"context"
	"strings"

	"github.com/nats-io/nats.go"
)

// WatchMaxDeliver counts JetStream's max-delivery advisories for a stream, the
// signal that a message was delivered the consumer's cap without an ack. It
// increments the max-deliver counter and calls onAdvisory (which may be nil)
// with the consumer's name. The subscription ends with ctx. Retrying and
// dead-lettering stay with the service; this only raises the alert.
func (c *Client) WatchMaxDeliver(ctx context.Context, stream string, onAdvisory func(consumer string)) {
	subject := "$JS.EVENT.ADVISORY.CONSUMER.MAX_DELIVERIES." + stream + ".*"
	sub, err := c.conn.Subscribe(subject, func(msg *nats.Msg) {
		parts := strings.Split(msg.Subject, ".")
		consumer := parts[len(parts)-1]
		c.metrics.maxDeliver.WithLabelValues(consumer).Inc()
		c.cfg.Logger.Warn("nats message reached max deliveries", "consumer", consumer)
		if onAdvisory != nil {
			onAdvisory(consumer)
		}
	})
	if err != nil {
		c.cfg.Logger.Warn("nats max-delivery advisory subscription failed", "error", err)

		return
	}
	context.AfterFunc(ctx, func() { _ = sub.Unsubscribe() })
}
