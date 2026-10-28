package email_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ralvarezdev/email"
)

const (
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
	t.Parallel()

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
			t.Parallel()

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
	t.Parallel()

	a := mustAddr(t, addrFoo, "Foo Bar")
	assert.Equal(t, `"Foo Bar" <foo@example.com>`, a.String())

	b := mustAddr(t, addrBare, "")
	assert.Equal(t, "<bare@example.com>", b.String())
}

func TestAddressAddr(t *testing.T) {
	t.Parallel()

	a := mustAddr(t, addrFoo, "Foo Bar")
	assert.Equal(t, addrFoo, a.Addr())
	assert.Equal(t, `"Foo Bar" <foo@example.com>`, a.String())

	var zero email.Address
	assert.Empty(t, zero.Addr())
}

func TestCanonicalAddress(t *testing.T) {
	t.Parallel()

	ok := []struct{ raw, want string }{
		{"foo@example.com", "foo@example.com"},
		{"  Foo@Example.COM  ", "foo@example.com"},
		{"Foo+Tag@Example.COM", "foo+tag@example.com"},
		{"ana@BÜCHER.de", "ana@xn--bcher-kva.de"},
		{"ana@b\u00fccher.de", "ana@xn--bcher-kva.de"}, // decomposed → NFC → IDNA
	}
	for _, c := range ok {
		got, err := email.CanonicalAddress(c.raw)
		require.NoError(t, err, c.raw)
		assert.Equal(t, c.want, got, c.raw)
	}

	// A decoration that NewAddress would strip is not a canonical form.
	for _, raw := range []string{
		"Foo Bar <foo@example.com>",
		"foo@example.com (work)",
		`"foo"@example.com`,
		"foo bar@example.com",
	} {
		_, err := email.CanonicalAddress(raw)
		require.ErrorIs(t, err, email.ErrNotBareAddress, raw)
	}
	for _, raw := range []string{"notanemail", ""} {
		_, err := email.CanonicalAddress(raw)
		require.Error(t, err, raw)
	}
}

func TestAddressIsZero(t *testing.T) {
	t.Parallel()

	var zero email.Address
	assert.True(t, zero.IsZero())

	a := mustAddr(t, addrX, "")
	assert.False(t, a.IsZero())
}

func TestMessageValidate(t *testing.T) {
	t.Parallel()

	from := mustAddr(t, addrSendlr, "")
	to := mustAddr(t, addrRecv, "")

	tests := []struct {
		target  error
		name    string
		msg     email.Message
		wantErr bool
	}{
		{
			target: nil,
			name:   "valid text only",
			msg: email.Message{
				MessageID: "",
				ReplyTo:   nil,
				From:      from,
				Subject:   "hi",
				HTML:      "",
				Text:      "hello",
				To:        []email.Address{to},
				CC:        nil,
				BCC:       nil,
			},
			wantErr: false,
		},
		{
			target: nil,
			name:   "valid html only",
			msg: email.Message{
				MessageID: "",
				ReplyTo:   nil,
				From:      from,
				Subject:   "hi",
				HTML:      "<p>hi</p>",
				Text:      "",
				To:        []email.Address{to},
				CC:        nil,
				BCC:       nil,
			},
			wantErr: false,
		},
		{
			target: nil,
			name:   "valid both",
			msg: email.Message{
				MessageID: "",
				ReplyTo:   nil,
				From:      from,
				Subject:   "hi",
				HTML:      "<p>hi</p>",
				Text:      "hi",
				To:        []email.Address{to},
				CC:        nil,
				BCC:       nil,
			},
			wantErr: false,
		},
		{
			target: email.ErrNoRecipients,
			name:   "no recipients",
			msg: email.Message{
				MessageID: "",
				ReplyTo:   nil,
				From:      from,
				Subject:   "hi",
				HTML:      "",
				Text:      "hello",
				To:        nil,
				CC:        nil,
				BCC:       nil,
			},
			wantErr: true,
		},
		{
			target: email.ErrNoBody,
			name:   "no body",
			msg: email.Message{
				MessageID: "",
				ReplyTo:   nil,
				From:      from,
				Subject:   "hi",
				HTML:      "",
				Text:      "",
				To:        []email.Address{to},
				CC:        nil,
				BCC:       nil,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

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

func TestNewAddress_StoresParsedAddress(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		addr     string
		dispName string
		want     string
	}{
		{"name-addr uses parsed name", "Foo Bar <foo@example.com>", "", `"Foo Bar" <foo@example.com>`},
		{"explicit name wins", "Foo Bar <foo@example.com>", "Other", `"Other" <foo@example.com>`},
		{"angle-bracketed bare", "<foo@example.com>", "", "<foo@example.com>"},
		{"bare with name", "foo@example.com", "Foo", `"Foo" <foo@example.com>`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, err := email.NewAddress(tt.addr, tt.dispName)
			require.NoError(t, err)
			assert.Equal(t, tt.want, a.String())
		})
	}
}

func TestNewAddress_NonASCII(t *testing.T) {
	t.Parallel()

	t.Run("domain is converted to punycode", func(t *testing.T) {
		t.Parallel()

		a, err := email.NewAddress("a@bücher.de", "")
		require.NoError(t, err)
		assert.Equal(t, "<a@xn--bcher-kva.de>", a.String())
	})

	t.Run("already ASCII domain untouched", func(t *testing.T) {
		t.Parallel()

		a, err := email.NewAddress("a@xn--bcher-kva.de", "")
		require.NoError(t, err)
		assert.Equal(t, "<a@xn--bcher-kva.de>", a.String())
	})

	t.Run("non-ASCII local part is rejected", func(t *testing.T) {
		t.Parallel()

		_, err := email.NewAddress("jörg@example.com", "")
		require.ErrorIs(t, err, email.ErrNonASCIIAddress)
	})

	t.Run("unconvertible domain is rejected", func(t *testing.T) {
		t.Parallel()

		_, err := email.NewAddress("a@exa\u200dmple\u00a0.com", "")
		require.Error(t, err)
	})

	t.Run("non-ASCII display name is kept", func(t *testing.T) {
		t.Parallel()

		a, err := email.NewAddress("a@example.com", "Jörg")
		require.NoError(t, err)
		assert.NotContains(t, a.String(), "ö")
	})
}

func TestMessageValidate_MessageID(t *testing.T) {
	t.Parallel()

	base := email.Message{Text: "x", To: []email.Address{mustAddr(t, addrRecv, "")}} //nolint:exhaustruct_v5 // partial
	tests := []struct {
		id      string
		wantErr bool
	}{
		{"", false},
		{"<abc.123@example.com>", false},
		{"abc@example.com", true},
		{"<abc@>", true},
		{"<@example.com>", true},
		{"<a@b>\r\nBcc: x@y.z", true},
		{"<a b@example.com>", true},
		{"<a@b@c>", true},
		{"<a@exämple.com>", true},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			t.Parallel()

			msg := base
			msg.MessageID = tt.id
			err := msg.Validate()
			if tt.wantErr {
				require.ErrorIs(t, err, email.ErrInvalidMessageID)
				return
			}
			require.NoError(t, err)
		})
	}
}
