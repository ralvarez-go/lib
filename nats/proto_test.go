package nats

import (
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestPublishProtoNil(t *testing.T) {
	var c Client
	err := c.PublishProto(t.Context(), "test.a", "id-1", "a", "test.a", nil)
	require.ErrorIs(t, err, ErrNilMessage)
}

func TestPublishProtoRoundTrip(t *testing.T) {
	r := newRig(t)
	client := r.client()
	ctx := t.Context()

	err := client.EnsureStream(ctx, jetstream.StreamConfig{ //nolint:exhaustruct // defaults for the rest
		Name:     "PROTO_TEST",
		Subjects: []string{"test.event.>"},
		Storage:  jetstream.MemoryStorage,
	})
	require.NoError(t, err)

	cons, err := client.EnsureConsumer(ctx, "PROTO_TEST", jetstream.ConsumerConfig{ //nolint:exhaustruct // defaults for the rest
		Durable:       "proto-reader",
		FilterSubject: "test.event.>",
		AckPolicy:     jetstream.AckExplicitPolicy,
	})
	require.NoError(t, err)

	ts := timestamppb.New(time.Unix(1700000000, 0).UTC())
	err = client.PublishProto(ctx, "test.event.fx.rate.updated", "evt-1", "fx", "rate.updated", ts)
	require.NoError(t, err)

	batch, err := cons.Fetch(1, jetstream.FetchMaxWait(2*time.Second))
	require.NoError(t, err)
	var msgs []jetstream.Msg
	for msg := range batch.Messages() {
		msgs = append(msgs, msg)
	}
	require.Len(t, msgs, 1)
	assert.Equal(t, ContentTypeProto, msgs[0].Headers().Get(HeaderContentType))
	assert.Equal(t, "rate.updated", msgs[0].Headers().Get(HeaderEventKind))

	var got timestamppb.Timestamp
	require.NoError(t, proto.Unmarshal(msgs[0].Data(), &got))
	assert.True(t, proto.Equal(ts, &got))
	require.NoError(t, msgs[0].Ack())
}
