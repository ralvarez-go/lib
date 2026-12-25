package nats

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"
)

// ErrNilMessage reports a nil protobuf message passed to PublishProto.
var ErrNilMessage = errors.New("nats: nil protobuf message")

// PublishProto marshals msg as protobuf, attaches ProtoHeaders(kind), and
// publishes it with dedupe id and metric lane.
func (c *Client) PublishProto(ctx context.Context, subject, id, lane, kind string, msg proto.Message) error {
	if msg == nil {
		return ErrNilMessage
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("nats: marshal %s: %w", kind, err)
	}

	return c.Publish(ctx, Message{
		Subject: subject,
		ID:      id,
		Lane:    lane,
		Header:  ProtoHeaders(kind),
		Data:    data,
	})
}
