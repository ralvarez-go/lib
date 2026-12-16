package outbox

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"time"
)

// Event is one fact to announce. The kit never interprets Payload.
type Event struct {
	// OccurredAt is when the fact happened, not when it was published.
	OccurredAt time.Time
	// ID is the event's identity (UUID v7); consumers dedupe on it.
	ID string
	// Type is a routing token the kit treats as opaque.
	Type string
	// AggregateID orders events: those of one aggregate are published in the order
	// they were appended. Empty means the event has no ordering requirement.
	AggregateID string
	// Payload is already encoded by the caller. Ids and short codes, never secrets.
	Payload []byte
	// Tries is how many times publishing this event already failed.
	Tries int
}

// ParkedEvent is an event the relay gave up on for now: the sink says no retry can
// publish it. It waits for an operator, and later events of its aggregate wait too.
type ParkedEvent struct {
	// ParkedAt is when the relay parked it.
	ParkedAt time.Time
	// Reason is the sink's refusal, valid UTF-8 and bounded, for the operator.
	Reason string
	Event
}

// Backlog is what the relay has yet to publish.
type Backlog struct {
	// Oldest is when the oldest unpublished event happened; zero when none is.
	Oldest time.Time
	// Unpublished is the number of events waiting for the relay.
	Unpublished int
	// Parked is the number of events waiting for an operator, not for the relay.
	Parked int
}

// NewEvent builds an event, minting its UUID v7 identity from at.
func NewEvent(typ, aggregateID string, payload []byte, at time.Time) (Event, error) {
	id, err := newID(at)
	if err != nil {
		return Event{}, err
	}

	return Event{
		OccurredAt:  at.UTC(),
		ID:          id,
		Type:        typ,
		AggregateID: aggregateID,
		Payload:     payload,
	}, nil
}

// UUID v7 byte offsets and bit masks from RFC 9562.
const (
	uuidVersionOffset = 6
	uuidVariantOffset = 8
	uuidVersionMask   = 0x0f
	uuidVersion7      = 0x70
	uuidVariantMask   = 0x3f
	uuidVariant10     = 0x80
)

// newID returns a UUID v7: 48 bits of Unix milliseconds, then random bits.
func newID(at time.Time) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("outbox: new event id: %w", err)
	}
	var ms [8]byte
	binary.BigEndian.PutUint64(ms[:], uint64(at.UnixMilli())) // the top 16 bits are zero until the year 10889
	copy(b[:6], ms[2:])
	b[uuidVersionOffset] = b[uuidVersionOffset]&uuidVersionMask | uuidVersion7
	b[uuidVariantOffset] = b[uuidVariantOffset]&uuidVariantMask | uuidVariant10

	h := hex.EncodeToString(b[:])

	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}
