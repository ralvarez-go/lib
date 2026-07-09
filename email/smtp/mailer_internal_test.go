package smtp

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ralvarezdev/email"
)

func mustTestAddr(t *testing.T, addr, name string) email.Address {
	t.Helper()
	a, err := email.NewAddress(addr, name)
	require.NoError(t, err)
	return a
}

func TestBuildMessage_Headers(t *testing.T) {
	t.Parallel()

	from := mustTestAddr(t, "sender@example.com", "Sender")
	to := mustTestAddr(t, "to@example.com", "")
	cc := mustTestAddr(t, "cc@example.com", "")
	bcc := mustTestAddr(t, "bcc@example.com", "")
	replyTo := mustTestAddr(t, "reply@example.com", "")

	msg := email.Message{
		ReplyTo: &replyTo,
		From:    from,
		Subject: "hi there",
		HTML:    "",
		Text:    "body",
		To:      []email.Address{to},
		CC:      []email.Address{cc},
		BCC:     []email.Address{bcc},
	}
	gm := buildMessage(msg, Config{From: email.Address{}, Host: "", Username: "", Password: "", Port: 0})

	assert.Equal(t, []string{from.String()}, gm.GetHeader(headerFrom))
	assert.Equal(t, []string{to.String()}, gm.GetHeader(headerTo))
	assert.Equal(t, []string{cc.String()}, gm.GetHeader(headerCC))
	assert.Equal(t, []string{bcc.String()}, gm.GetHeader(headerBCC))
	assert.Equal(t, []string{replyTo.String()}, gm.GetHeader(headerReplyTo))
	assert.Equal(t, []string{"hi there"}, gm.GetHeader(headerSubject))
}

func TestBuildMessage_OmitsEmptyCCBCCReplyTo(t *testing.T) {
	t.Parallel()

	from := mustTestAddr(t, "sender@example.com", "")
	to := mustTestAddr(t, "to@example.com", "")

	msg := email.Message{
		ReplyTo: nil,
		From:    from,
		Subject: "",
		HTML:    "",
		Text:    "body",
		To:      []email.Address{to},
		CC:      nil,
		BCC:     nil,
	}
	gm := buildMessage(msg, Config{From: email.Address{}, Host: "", Username: "", Password: "", Port: 0})

	assert.Empty(t, gm.GetHeader(headerCC))
	assert.Empty(t, gm.GetHeader(headerBCC))
	assert.Empty(t, gm.GetHeader(headerReplyTo))
}

func TestBuildMessage_DefaultFromSubstitution(t *testing.T) {
	t.Parallel()

	defaultFrom := mustTestAddr(t, "default@example.com", "")
	to := mustTestAddr(t, "to@example.com", "")

	msg := email.Message{
		ReplyTo: nil,
		From:    email.Address{},
		Subject: "",
		HTML:    "",
		Text:    "body",
		To:      []email.Address{to},
		CC:      nil,
		BCC:     nil,
	}
	gm := buildMessage(msg, Config{From: defaultFrom, Host: "", Username: "", Password: "", Port: 0})

	assert.Equal(t, []string{defaultFrom.String()}, gm.GetHeader(headerFrom))
}

func TestBuildMessage_ExplicitFromNotOverridden(t *testing.T) {
	t.Parallel()

	explicitFrom := mustTestAddr(t, "explicit@example.com", "")
	defaultFrom := mustTestAddr(t, "default@example.com", "")
	to := mustTestAddr(t, "to@example.com", "")

	msg := email.Message{
		ReplyTo: nil,
		From:    explicitFrom,
		Subject: "",
		HTML:    "",
		Text:    "body",
		To:      []email.Address{to},
		CC:      nil,
		BCC:     nil,
	}
	gm := buildMessage(msg, Config{From: defaultFrom, Host: "", Username: "", Password: "", Port: 0})

	assert.Equal(t, []string{explicitFrom.String()}, gm.GetHeader(headerFrom))
}

func TestBuildMessage_Body(t *testing.T) {
	t.Parallel()

	from := mustTestAddr(t, "sender@example.com", "")
	to := mustTestAddr(t, "to@example.com", "")

	tests := []struct {
		name     string
		text     string
		html     string
		wantText bool
		wantHTML bool
	}{
		{"text only", "plain body", "", true, false},
		{"html only", "", "<p>html body</p>", false, true},
		{"both, alternative", "plain body", "<p>html body</p>", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msg := email.Message{
				ReplyTo: nil,
				From:    from,
				Subject: "",
				HTML:    tt.html,
				Text:    tt.text,
				To:      []email.Address{to},
				CC:      nil,
				BCC:     nil,
			}
			gm := buildMessage(msg, Config{From: email.Address{}, Host: "", Username: "", Password: "", Port: 0})

			var buf bytes.Buffer
			_, err := gm.WriteTo(&buf)
			require.NoError(t, err)
			raw := buf.String()

			assert.Equal(t, tt.wantText, bytes.Contains(buf.Bytes(), []byte(mimeTextPlain)), raw)
			assert.Equal(t, tt.wantHTML, bytes.Contains(buf.Bytes(), []byte(mimeTextHTML)), raw)
		})
	}
}
