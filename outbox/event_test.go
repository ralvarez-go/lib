package outbox_test

import (
	"regexp"
	"testing"
	"time"

	"go.ralva.dev/lib/outbox"
)

func TestNewEventMintsAUUIDv7FromTheTime(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 10, 31, 8, 30, 0, 0, time.UTC)
	e, err := outbox.NewEvent("thing.happened", "agg", []byte("p"), at)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(e.ID) {
		t.Fatalf("ID %q is not a UUID v7", e.ID)
	}
	// The first 48 bits are the Unix milliseconds.
	if got := e.ID[:8] + e.ID[9:13]; got != msHex(at) {
		t.Fatalf("ID time bits %s, want %s", got, msHex(at))
	}
	if e.Type != "thing.happened" || e.AggregateID != "agg" || string(e.Payload) != "p" || !e.OccurredAt.Equal(at) {
		t.Fatalf("event = %+v", e)
	}

	other, _ := outbox.NewEvent("t", "a", nil, at)
	if other.ID == e.ID {
		t.Fatal("two events must not share an id")
	}
}

func msHex(at time.Time) string {
	const digits = "0123456789abcdef"
	ms := uint64(at.UnixMilli())
	out := make([]byte, 12)
	for i := 11; i >= 0; i-- {
		out[i] = digits[ms&0xf]
		ms >>= 4
	}

	return string(out)
}
