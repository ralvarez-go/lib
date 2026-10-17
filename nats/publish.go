package natskit

import (
	"context"
	"fmt"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// Message is one publish. ID is the dedupe message id: publishing the same ID
// twice inside the stream's duplicate window stores one message, which makes a
// retried publish safe.
type Message struct {
	// Header is optional message metadata.
	Header nats.Header
	// Subject is where the message goes.
	Subject string
	// ID is the dedupe id; empty disables deduplication for this message.
	ID string
	// Lane labels the publish metrics, for example a channel or an event kind.
	Lane string
	// Data is the message body.
	Data []byte
}

// Publish sends the message and waits for the server's acknowledgement, bounded
// by Config.PublishTimeout.
func (c *Client) Publish(ctx context.Context, message Message) error {
	msg := nats.NewMsg(message.Subject)
	msg.Data = message.Data
	for key, values := range message.Header {
		for _, value := range values {
			msg.Header.Add(key, value)
		}
	}

	var options []jetstream.PublishOpt
	if message.ID != "" {
		options = append(options, jetstream.WithMsgID(message.ID))
	}

	publishCtx, cancel := context.WithTimeout(ctx, c.cfg.PublishTimeout)
	defer cancel()
	if _, err := c.js.PublishMsg(publishCtx, msg, options...); err != nil {
		c.metrics.publishFailures.WithLabelValues(message.Lane).Inc()

		return fmt.Errorf("natskit: publish to %s: %w", message.Subject, err)
	}
	c.metrics.published.WithLabelValues(message.Lane).Inc()

	return nil
}
