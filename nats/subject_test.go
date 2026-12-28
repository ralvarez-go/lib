package nats_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.ralva.dev/lib/nats"
)

func TestValidToken(t *testing.T) {
	valid := []string{"a", "finance", "usd-ves", "app-123", "low_stock", "email_bounced", strings.Repeat("a", nats.MaxTokenLen)}
	for _, tok := range valid {
		assert.True(t, nats.ValidToken(tok), "expected valid: %q", tok)
	}

	invalid := []string{
		"", "-lead", "_lead", "Upper", "with.dot", "wild*", "gt>", "space here",
		strings.Repeat("a", nats.MaxTokenLen+1),
	}
	for _, tok := range invalid {
		assert.False(t, nats.ValidToken(tok), "expected invalid: %q", tok)
	}
}

func TestEventSubject(t *testing.T) {
	subj, err := nats.EventSubject("ralvarez.notifier.event.v1.", "finance", "delivery", "failed")
	require.NoError(t, err)
	assert.Equal(t, "ralvarez.notifier.event.v1.finance.delivery.failed", subj)

	subj, err = nats.EventSubject("ralvarez.fx.event.v1", "usd-ves", "rate", "updated")
	require.NoError(t, err)
	assert.Equal(t, "ralvarez.fx.event.v1.usd-ves.rate.updated", subj)

	cases := [][4]string{
		{"", "finance", "delivery", "failed"},
		{"ralvarez.>", "finance", "delivery", "failed"},
		{"ralvarez.fx.event.v1", "finance.other", "rate", "updated"},
		{"ralvarez.fx.event.v1", "usd-ves", "rate*", "updated"},
		{"ralvarez.fx.event.v1", "usd-ves", "rate", "Bad"},
	}
	for _, c := range cases {
		_, err := nats.EventSubject(c[0], c[1], c[2], c[3])
		require.Error(t, err, "case=%v", c)
		assert.True(t, errors.Is(err, nats.ErrInvalidToken), "case=%v err=%v", c, err)
	}
}

func TestProtoHeaders(t *testing.T) {
	h := nats.ProtoHeaders("delivery.failed")
	assert.Equal(t, nats.ContentTypeProto, h.Get(nats.HeaderContentType))
	assert.Equal(t, "delivery.failed", h.Get(nats.HeaderEventKind))

	hEmpty := nats.ProtoHeaders("")
	assert.Equal(t, nats.ContentTypeProto, hEmpty.Get(nats.HeaderContentType))
	assert.Empty(t, hEmpty.Get(nats.HeaderEventKind))
}
