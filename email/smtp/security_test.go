package smtp_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ralvarezdev/email"
	"github.com/ralvarezdev/email/smtp"
)

const scramMechs = "SCRAM-SHA-256 SCRAM-SHA-1 CRAM-MD5 PLAIN LOGIN"

func TestMailer_Send_StrippedSTARTTLSNeverAuthenticates(t *testing.T) {
	t.Parallel()

	for _, mode := range []smtp.TLSMode{smtp.TLSAuto, smtp.TLSStartTLSRequired} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Parallel()

			// STARTTLS is not advertised: a MITM stripped it.
			srv := newScriptedServer(t, func(s *scriptedServer) { s.AuthMechs = scramMechs })
			cfg := cfgFor(t, srv, mode)
			cfg.Username, cfg.Password = "user", "secret"

			err := smtp.NewMailer(cfg).Send(t.Context(), testMessage(t))
			require.Error(t, err)
			require.ErrorIs(t, err, smtp.ErrTLSRequired)

			var se *smtp.SendError
			require.ErrorAs(t, err, &se)
			assert.True(t, se.IsPermanent())
			assert.Empty(t, srv.AuthCommands(), "no AUTH bytes may reach an unencrypted link")
			assert.Empty(t, srv.Messages())
		})
	}
}

func TestMailer_Send_AutoWithoutCredentialsStaysCleartext(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, func(s *scriptedServer) { s.AuthMechs = scramMechs })
	require.NoError(t, smtp.NewMailer(cfgFor(t, srv, smtp.TLSAuto)).Send(t.Context(), testMessage(t)))
	assert.False(t, srv.SawTLS())
	assert.Empty(t, srv.AuthCommands())
}

func TestMailer_Send_AutoWithCredentialsUpgradesThenAuthenticates(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, func(s *scriptedServer) { s.StartTLS, s.RequireAuth = true, true })
	cfg := cfgFor(t, srv, smtp.TLSAuto)
	cfg.Username, cfg.Password = "user", "secret"

	require.NoError(t, smtp.NewMailer(cfg).Send(t.Context(), testMessage(t)))
	assert.True(t, srv.SawTLS())
	assert.Equal(t, []string{"user"}, srv.Authenticated())
}

func TestMailer_Send_TLSNoneStillAuthenticatesInCleartext(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, func(s *scriptedServer) { s.RequireAuth = true })
	cfg := cfgFor(t, srv, smtp.TLSNone)
	cfg.Username, cfg.Password = "user", "secret"

	require.NoError(t, smtp.NewMailer(cfg).Send(t.Context(), testMessage(t)))
	assert.Equal(t, []string{"user"}, srv.Authenticated())
}

func TestMailer_Send_UntrustedCertificateIsPermanent(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, func(s *scriptedServer) { s.StartTLS = true })
	cfg := cfgFor(t, srv, smtp.TLSStartTLSRequired)
	cfg.TLSConfig = nil // system roots: the self-signed test CA is unknown

	err := smtp.NewMailer(cfg).Send(t.Context(), testMessage(t))
	var se *smtp.SendError
	require.ErrorAs(t, err, &se)
	assert.True(t, se.IsPermanent())
}

func TestMessage_MessageID_IsStableAcrossSends(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, nil)
	m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone))
	msg := testMessage(t)
	msg.MessageID = "<stable-1@example.com>"

	require.NoError(t, m.Send(t.Context(), msg))
	require.NoError(t, m.Send(t.Context(), msg))

	got := srv.Messages()
	require.Len(t, got, 2)
	for _, g := range got {
		assert.Contains(t, g.Data, "Message-ID: <stable-1@example.com>")
	}
}

func TestMessage_MessageID_GeneratedWhenZero(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, nil)
	m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone))
	require.NoError(t, m.Send(t.Context(), testMessage(t)))
	require.NoError(t, m.Send(t.Context(), testMessage(t)))

	got := srv.Messages()
	require.Len(t, got, 2)
	id := func(d string) string {
		for l := range strings.SplitSeq(d, "\n") {
			if strings.HasPrefix(l, "Message-ID:") {
				return l
			}
		}
		return ""
	}
	assert.NotEmpty(t, id(got[0].Data))
	assert.NotEqual(t, id(got[0].Data), id(got[1].Data))
}

func TestMailer_Send_RejectsInvalidMessageID(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, nil)
	msg := testMessage(t)
	msg.MessageID = "<a@b>\r\nBcc: evil@example.com"

	err := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone)).Send(t.Context(), msg)
	require.ErrorIs(t, err, email.ErrInvalidMessageID)
	assert.Empty(t, srv.Messages())
}

func TestConfig_Warnings(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // partial on purpose
	base := smtp.Config{Host: "h", Port: 587, Username: "u", Password: "p"}
	tests := []struct {
		mut  func(*smtp.Config)
		name string
		want bool
	}{
		{func(*smtp.Config) {}, "auto creds 587", true},
		{func(c *smtp.Config) { c.Port = 465 }, "auto creds 465", false},
		{func(c *smtp.Config) { c.Username = "" }, "auto no creds", false},
		{func(c *smtp.Config) { c.TLS = smtp.TLSStartTLSRequired }, "required", false},
		{func(c *smtp.Config) { c.TLS = smtp.TLSImplicit }, "implicit", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := base
			tt.mut(&cfg)
			w := cfg.Warnings()
			if tt.want {
				require.Len(t, w, 1)
				assert.Contains(t, w[0], "TLSStartTLSRequired")
				return
			}
			assert.Empty(t, w)
		})
	}
}

func TestNewMailer_LogsWarningForTLSAutoWithCredentials(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	//nolint:exhaustruct_v5 // partial on purpose
	cfg := smtp.Config{Host: "h", Port: 587, Username: "u", Password: "p"}
	cfg.Logger = slog.New(slog.NewTextHandler(&buf, nil))
	smtp.NewMailer(cfg)
	assert.Contains(t, buf.String(), "level=WARN")
	assert.Contains(t, buf.String(), "TLSStartTLSRequired")

	buf.Reset()
	cfg.TLS = smtp.TLSStartTLSRequired
	smtp.NewMailer(cfg)
	assert.Empty(t, buf.String())
}
