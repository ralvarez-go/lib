package memory_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ralvarezdev/email"
	"github.com/ralvarezdev/email/memory"
)

var (
	addrNoReply = "noreply@example.com"
	addrUser    = "user@example.com"
	addrA       = "a@example.com"
	addrB       = "b@example.com"
)

func mustAddr(t *testing.T, addr, name string) email.Address {
	t.Helper()
	a, err := email.NewAddress(addr, name)
	require.NoError(t, err)
	return a
}

func TestMailer_Send_CapturesMessage(t *testing.T) {
	m := memory.NewMailer()
	from := mustAddr(t, addrNoReply, "No Reply")
	to := mustAddr(t, addrUser, "User")

	msg := email.Message{
		From:    from,
		To:      []email.Address{to},
		Subject: "Reset your password",
		Text:    "Click here: https://example.com/reset",
		HTML:    `<p>Click <a href="https://example.com/reset">here</a></p>`,
	}

	err := m.Send(context.Background(), msg)
	require.NoError(t, err)

	sent := m.Sent()
	require.Len(t, sent, 1)
	assert.Equal(t, "Reset your password", sent[0].Subject)
	assert.Equal(t, msg.Text, sent[0].Text)
	assert.Equal(t, msg.HTML, sent[0].HTML)
}

func TestMailer_Send_RejectsNoRecipients(t *testing.T) {
	m := memory.NewMailer()
	from := mustAddr(t, addrNoReply, "")

	err := m.Send(context.Background(), email.Message{From: from, Subject: "hi", Text: "body"})
	require.ErrorIs(t, err, email.ErrNoRecipients)
}

func TestMailer_Send_RejectsNoBody(t *testing.T) {
	m := memory.NewMailer()
	from := mustAddr(t, addrNoReply, "")
	to := mustAddr(t, addrUser, "")

	err := m.Send(context.Background(), email.Message{From: from, To: []email.Address{to}, Subject: "hi"})
	require.ErrorIs(t, err, email.ErrNoBody)
}

func TestMailer_Reset(t *testing.T) {
	m := memory.NewMailer()
	from := mustAddr(t, addrA, "")
	to := mustAddr(t, addrB, "")
	msg := email.Message{From: from, To: []email.Address{to}, Subject: "x", Text: "y"}

	require.NoError(t, m.Send(context.Background(), msg))
	require.Len(t, m.Sent(), 1)

	m.Reset()
	assert.Empty(t, m.Sent())
}

func TestMailer_Send_CapturesMultiple(t *testing.T) {
	m := memory.NewMailer()
	from := mustAddr(t, addrA, "")
	to := mustAddr(t, addrB, "")

	for i := range 3 {
		msg := email.Message{
			From:    from,
			To:      []email.Address{to},
			Subject: fmt.Sprintf("msg %d", i),
			Text:    "body",
		}
		require.NoError(t, m.Send(context.Background(), msg))
	}

	assert.Len(t, m.Sent(), 3)
}

func TestMailer_Sent_ReturnsCopy(t *testing.T) {
	m := memory.NewMailer()
	from := mustAddr(t, addrA, "")
	to := mustAddr(t, addrB, "")
	msg := email.Message{From: from, To: []email.Address{to}, Subject: "x", Text: "y"}

	require.NoError(t, m.Send(context.Background(), msg))

	snap1 := m.Sent()
	require.NoError(t, m.Send(context.Background(), msg))
	snap2 := m.Sent()

	// snap1 must not be affected by the second send
	assert.Len(t, snap1, 1)
	assert.Len(t, snap2, 2)
}
