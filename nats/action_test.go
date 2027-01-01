package nats

import "testing"

func TestActionString(t *testing.T) {
	t.Parallel()

	cases := []struct {
		action Action
		want   string
	}{
		{ActionAck, "ack"},
		{ActionNak, "nak"},
		{ActionTerm, "term"},
		{ActionLeave, "leave"},
		{Action(99), "unknown"},
	}
	for _, c := range cases {
		if got := c.action.String(); got != c.want {
			t.Errorf("Action(%d).String() = %q, want %q", c.action, got, c.want)
		}
	}
}
