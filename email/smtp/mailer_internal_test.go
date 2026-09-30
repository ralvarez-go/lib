package smtp

import (
	"bytes"
	"testing"

	gomail "github.com/wneessen/go-mail"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ralvarezdev/email"
)

func testConfig(from email.Address) Config {
	return Config{
		TLSConfig: nil, From: from, Host: "", Username: "", Password: "",
		LocalName: "", Port: 0, Timeout: 0, TLS: TLSAuto,
	}
}

func mustBuild(t *testing.T, msg email.Message, cfg Config) *gomail.Msg {
	t.Helper()
	gm, err := buildMessage(msg, cfg)
	require.NoError(t, err)
	return gm
}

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
	gm := mustBuild(t, msg, testConfig(email.Address{}))

	assert.Equal(t, []string{from.String()}, gm.GetAddrHeaderString(gomail.HeaderFrom))
	assert.Equal(t, []string{to.String()}, gm.GetAddrHeaderString(gomail.HeaderTo))
	assert.Equal(t, []string{cc.String()}, gm.GetAddrHeaderString(gomail.HeaderCc))
	assert.Equal(t, []string{bcc.String()}, gm.GetAddrHeaderString(gomail.HeaderBcc))
	assert.Equal(t, []string{replyTo.String()}, gm.GetAddrHeaderString(gomail.HeaderReplyTo))
	assert.Equal(t, []string{"hi there"}, gm.GetGenHeader(gomail.HeaderSubject))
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
	gm := mustBuild(t, msg, testConfig(email.Address{}))

	assert.Empty(t, gm.GetAddrHeaderString(gomail.HeaderCc))
	assert.Empty(t, gm.GetAddrHeaderString(gomail.HeaderBcc))
	assert.Empty(t, gm.GetAddrHeaderString(gomail.HeaderReplyTo))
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
	gm := mustBuild(t, msg, testConfig(defaultFrom))

	assert.Equal(t, []string{defaultFrom.String()}, gm.GetAddrHeaderString(gomail.HeaderFrom))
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
	gm := mustBuild(t, msg, testConfig(defaultFrom))

	assert.Equal(t, []string{explicitFrom.String()}, gm.GetAddrHeaderString(gomail.HeaderFrom))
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
			gm := mustBuild(t, msg, testConfig(email.Address{}))

			var buf bytes.Buffer
			_, err := gm.WriteTo(&buf)
			require.NoError(t, err)
			raw := buf.String()

			assert.Equal(t, tt.wantText, bytes.Contains(buf.Bytes(), []byte(mimeTextPlain)), raw)
			assert.Equal(t, tt.wantHTML, bytes.Contains(buf.Bytes(), []byte(mimeTextHTML)), raw)
		})
	}
}
