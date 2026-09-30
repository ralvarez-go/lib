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

const (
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
	t.Parallel()

	m := memory.NewMailer()
	from := mustAddr(t, addrNoReply, "No Reply")
	to := mustAddr(t, addrUser, "User")

	msg := email.Message{
		MessageID: "",
		ReplyTo:   nil,
		From:      from,
		Subject:   "Reset your password",
		HTML:      `<p>Click <a href="https://example.com/reset">here</a></p>`,
		Text:      "Click here: https://example.com/reset",
		To:        []email.Address{to},
		CC:        nil,
		BCC:       nil,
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
	t.Parallel()

	m := memory.NewMailer()
	from := mustAddr(t, addrNoReply, "")

	msg := email.Message{
		ReplyTo:   nil,
		From:      from,
		Subject:   "hi",
		HTML:      "",
		Text:      "body",
		To:        nil,
		CC:        nil,
		BCC:       nil,
		MessageID: "",
	}
	err := m.Send(context.Background(), msg)
	require.ErrorIs(t, err, email.ErrNoRecipients)
}

func TestMailer_Send_RejectsNoBody(t *testing.T) {
	t.Parallel()

	m := memory.NewMailer()
	from := mustAddr(t, addrNoReply, "")
	to := mustAddr(t, addrUser, "")

	msg := email.Message{
		MessageID: "",
		ReplyTo:   nil,
		From:      from,
		Subject:   "hi",
		HTML:      "",
		Text:      "",
		To:        []email.Address{to},
		CC:        nil,
		BCC:       nil,
	}
	err := m.Send(context.Background(), msg)
	require.ErrorIs(t, err, email.ErrNoBody)
}

func TestMailer_Reset(t *testing.T) {
	t.Parallel()

	m := memory.NewMailer()
	from := mustAddr(t, addrA, "")
	to := mustAddr(t, addrB, "")
	msg := email.Message{
		MessageID: "",
		ReplyTo:   nil,
		From:      from,
		Subject:   "x",
		HTML:      "",
		Text:      "y",
		To:        []email.Address{to},
		CC:        nil,
		BCC:       nil,
	}

	require.NoError(t, m.Send(context.Background(), msg))
	require.Len(t, m.Sent(), 1)

	m.Reset()
	assert.Empty(t, m.Sent())
}

func TestMailer_Send_CapturesMultiple(t *testing.T) {
	t.Parallel()

	m := memory.NewMailer()
	from := mustAddr(t, addrA, "")
	to := mustAddr(t, addrB, "")

	for i := range 3 {
		msg := email.Message{
			MessageID: "",
			ReplyTo:   nil,
			From:      from,
			Subject:   fmt.Sprintf("msg %d", i),
			HTML:      "",
			Text:      "body",
			To:        []email.Address{to},
			CC:        nil,
			BCC:       nil,
		}
		require.NoError(t, m.Send(context.Background(), msg))
	}

	assert.Len(t, m.Sent(), 3)
}

func TestMailer_Sent_ReturnsCopy(t *testing.T) {
	t.Parallel()

	m := memory.NewMailer()
	from := mustAddr(t, addrA, "")
	to := mustAddr(t, addrB, "")
	msg := email.Message{
		MessageID: "",
		ReplyTo:   nil,
		From:      from,
		Subject:   "x",
		HTML:      "",
		Text:      "y",
		To:        []email.Address{to},
		CC:        nil,
		BCC:       nil,
	}

	require.NoError(t, m.Send(context.Background(), msg))

	snap1 := m.Sent()
	require.NoError(t, m.Send(context.Background(), msg))
	snap2 := m.Sent()

	// snap1 must not be affected by the second send
	assert.Len(t, snap1, 1)
	assert.Len(t, snap2, 2)
}
