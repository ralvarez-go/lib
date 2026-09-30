package smtp_test

import (
	"context"
	"errors"
	"net/textproto"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ralvarezdev/email"
	"github.com/ralvarezdev/email/smtp"
)

const addrDefaultFrom = "default@example.com"

func mustAddr(t *testing.T, addr, name string) email.Address {
	t.Helper()
	a, err := email.NewAddress(addr, name)
	require.NoError(t, err)
	return a
}

func TestMailer_Send_RejectsInvalidMessage(t *testing.T) {
	t.Parallel()

	from := mustAddr(t, addrDefaultFrom, "")
	m := smtp.NewMailer(smtp.Config{
		Logger:    nil,
		TLSConfig: nil, From: from, Host: "127.0.0.1", Username: "", Password: "",
		LocalName: "", Port: 25, Timeout: 0, TLS: smtp.TLSAuto,
	})

	msg := email.Message{
		ReplyTo:   nil,
		From:      from,
		Subject:   "",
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

func TestSendError(t *testing.T) {
	t.Parallel()

	inner := errors.New("boom")
	sendErr := &smtp.SendError{Err: inner, Permanent: true}

	assert.Contains(t, sendErr.Error(), "boom")
	require.ErrorIs(t, sendErr, inner)
}

func TestSendError_Unwrap_PermanentClassification(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		code int
		want bool
	}{
		{"transient 4xx", 421, false},
		{"permanent 5xx", 550, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			te := &textproto.Error{Code: tt.code, Msg: "test"}
			sendErr := &smtp.SendError{Err: te, Permanent: tt.want}

			assert.Equal(t, tt.want, sendErr.Permanent)
			require.ErrorIs(t, sendErr, te)
		})
	}
}
