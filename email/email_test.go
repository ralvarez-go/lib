package email_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ralvarezdev/email"
)

var (
	addrFoo    = "foo@example.com"
	addrBare   = "bare@example.com"
	addrX      = "x@example.com"
	addrSendlr = "sender@example.com"
	addrRecv   = "recv@example.com"
)

func mustAddr(t *testing.T, addr, name string) email.Address {
	t.Helper()
	a, err := email.NewAddress(addr, name)
	require.NoError(t, err)
	return a
}

func TestNewAddress(t *testing.T) {
	tests := []struct {
		name     string
		addr     string
		dispName string
		wantErr  bool
	}{
		{"valid bare email", addrFoo, "", false},
		{"valid with display name", addrFoo, "Foo Bar", false},
		{"empty string", "", "", true},
		{"missing @", "notanemail", "", true},
		{"missing domain", "foo@", "", true},
		{"missing local", "@example.com", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := email.NewAddress(tt.addr, tt.dispName)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.NotEmpty(t, a.String())
		})
	}
}

func TestAddressString(t *testing.T) {
	a := mustAddr(t, addrFoo, "Foo Bar")
	assert.Equal(t, `"Foo Bar" <foo@example.com>`, a.String())

	b := mustAddr(t, addrBare, "")
	assert.Equal(t, "<bare@example.com>", b.String())
}

func TestAddressIsZero(t *testing.T) {
	var zero email.Address
	assert.True(t, zero.IsZero())

	a := mustAddr(t, addrX, "")
	assert.False(t, a.IsZero())
}

func TestMessageValidate(t *testing.T) {
	from := mustAddr(t, addrSendlr, "")
	to := mustAddr(t, addrRecv, "")

	tests := []struct {
		target  error
		name    string
		msg     email.Message
		wantErr bool
	}{
		{
			name: "valid text only",
			msg:  email.Message{From: from, To: []email.Address{to}, Subject: "hi", Text: "hello"},
		},
		{
			name: "valid html only",
			msg:  email.Message{From: from, To: []email.Address{to}, Subject: "hi", HTML: "<p>hi</p>"},
		},
		{
			name: "valid both",
			msg:  email.Message{From: from, To: []email.Address{to}, Subject: "hi", Text: "hi", HTML: "<p>hi</p>"},
		},
		{
			name:    "no recipients",
			msg:     email.Message{From: from, Subject: "hi", Text: "hello"},
			wantErr: true,
			target:  email.ErrNoRecipients,
		},
		{
			name:    "no body",
			msg:     email.Message{From: from, To: []email.Address{to}, Subject: "hi"},
			wantErr: true,
			target:  email.ErrNoBody,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.msg.Validate()
			if tt.wantErr {
				require.Error(t, err)
				if tt.target != nil {
					require.ErrorIs(t, err, tt.target)
				}
				return
			}
			require.NoError(t, err)
		})
	}
}
