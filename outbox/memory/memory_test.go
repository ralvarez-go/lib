package memory_test

import (
	"testing"

	"go.ralva.dev/outbox/memory"
	"go.ralva.dev/outbox/storetest"
)

func TestConformance(t *testing.T) {
	t.Parallel()

	storetest.Run(t, func(*testing.T) storetest.Fixture {
		s := memory.New()

		return storetest.Fixture{Store: s, Writer: s, Tx: s}
	})
}

func TestQueueConformance(t *testing.T) {
	t.Parallel()

	storetest.RunQueue(t, func(*testing.T) storetest.QueueFixture {
		q := memory.NewQueue()

		return storetest.QueueFixture{Queue: q, Producer: q, Tx: q}
	})
}
