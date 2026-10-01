package smtp_test

import (
	"context"
	"crypto/tls"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ralvarezdev/email"
	"github.com/ralvarezdev/email/smtp"
)

func cfgFor(t *testing.T, srv *scriptedServer, mode smtp.TLSMode) smtp.Config {
	t.Helper()
	return smtp.Config{
		TLSConfig: &tls.Config{RootCAs: srv.RootCAs, MinVersion: tls.VersionTLS12}, //nolint:exhaustruct_v5 // stdlib
		From:      mustAddr(t, addrDefaultFrom, ""),
		Host:      srv.Host(),
		Username:  "",
		Password:  "",
		LocalName: "",
		Port:      srv.Port(),
		Timeout:   5 * time.Second,
		TLS:       mode,
		Logger:    nil,
	}
}

func testMessage(t *testing.T) email.Message {
	t.Helper()
	return email.Message{
		MessageID: "",
		ReplyTo:   nil,
		From:      mustAddr(t, "sender@example.com", "Sender"),
		Subject:   "hello",
		HTML:      "",
		Text:      "body text",
		To:        []email.Address{mustAddr(t, "to@example.com", "")},
		CC:        nil,
		BCC:       nil,
	}
}

func TestMailer_Send_Success(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, nil)
	m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone))

	require.NoError(t, m.Send(t.Context(), testMessage(t)))

	got := srv.Messages()
	require.Len(t, got, 1)
	assert.Contains(t, got[0].From, "sender@example.com")
	assert.Contains(t, got[0].Data, "Subject: hello")
	assert.Contains(t, got[0].Data, "body text")
	assert.False(t, srv.SawTLS())
}

func TestMailer_Send_DefaultFrom(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, nil)
	m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone))
	msg := testMessage(t)
	msg.From = email.Address{}

	require.NoError(t, m.Send(t.Context(), msg))
	require.Len(t, srv.Messages(), 1)
	assert.Contains(t, srv.Messages()[0].From, addrDefaultFrom)
}

func TestMailer_Send_MultiRecipientAndBccNotInHeaders(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, nil)
	m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone))
	msg := testMessage(t)
	msg.To = append(msg.To, mustAddr(t, "to2@example.com", ""))
	msg.CC = []email.Address{mustAddr(t, "cc@example.com", "")}
	msg.BCC = []email.Address{mustAddr(t, "secret-bcc@example.com", "")}
	msg.HTML = "<p>html body</p>"

	require.NoError(t, m.Send(t.Context(), msg))

	got := srv.Messages()
	require.Len(t, got, 1)
	require.Len(t, got[0].To, 4)
	joined := strings.Join(got[0].To, " ")
	for _, want := range []string{"to@example.com", "to2@example.com", "cc@example.com", "secret-bcc@example.com"} {
		assert.Contains(t, joined, want)
	}
	assert.Contains(t, got[0].Data, "To:")
	assert.Contains(t, got[0].Data, "cc@example.com")
	assert.NotContains(t, got[0].Data, "secret-bcc@example.com")
	assert.NotContains(t, got[0].Data, "Bcc:")
	assert.Contains(t, got[0].Data, "multipart/alternative")
}

func TestMailer_Send_ErrorClassification(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		verb          string
		reply         string
		wantPermanent bool
	}{
		{"rcpt 550 permanent", "RCPT", "550 5.1.1 no such user", true},
		{"rcpt 450 transient", "RCPT", "450 4.2.0 mailbox busy", false},
		{"mail 421 transient", "MAIL", "421 4.3.2 shutting down", false},
		{"mail 554 permanent", "MAIL", "554 5.7.1 rejected", true},
		{"data end 552 permanent", "DATA_END", "552 5.3.4 too big", true},
		{"data end 451 transient", "DATA_END", "451 4.3.0 local error", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := newScriptedServer(t, func(s *scriptedServer) { s.Replies[tt.verb] = tt.reply })
			m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone))

			err := m.Send(t.Context(), testMessage(t))
			require.Error(t, err)

			var se *smtp.SendError
			require.ErrorAs(t, err, &se)
			assert.Equal(t, tt.wantPermanent, se.Permanent)
			assert.Equal(t, tt.wantPermanent, se.IsPermanent())
			assert.Equal(t, !tt.wantPermanent, se.Temporary())

			var c email.Classified
			require.ErrorAs(t, err, &c)
			assert.Equal(t, tt.wantPermanent, c.IsPermanent())
		})
	}
}

func TestMailer_Send_ConnectionRefusedIsTransient(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, nil)
	cfg := cfgFor(t, srv, smtp.TLSNone)
	require.NoError(t, srv.listener.Close())

	err := smtp.NewMailer(cfg).Send(t.Context(), testMessage(t))
	var se *smtp.SendError
	require.ErrorAs(t, err, &se)
	assert.False(t, se.Permanent)
}

func TestMailer_Send_StartTLS(t *testing.T) {
	t.Parallel()

	t.Run("required and offered succeeds over TLS", func(t *testing.T) {
		t.Parallel()

		srv := newScriptedServer(t, func(s *scriptedServer) { s.StartTLS = true })
		m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSStartTLSRequired))

		require.NoError(t, m.Send(t.Context(), testMessage(t)))
		assert.True(t, srv.SawTLS())
		assert.Len(t, srv.Messages(), 1)
	})

	t.Run("required but not offered fails", func(t *testing.T) {
		t.Parallel()

		srv := newScriptedServer(t, nil)
		m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSStartTLSRequired))

		err := m.Send(t.Context(), testMessage(t))
		require.Error(t, err)
		assert.Empty(t, srv.Messages())
	})

	t.Run("auto without STARTTLS falls back to plaintext", func(t *testing.T) {
		t.Parallel()

		srv := newScriptedServer(t, nil)
		m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSAuto))

		require.NoError(t, m.Send(t.Context(), testMessage(t)))
		assert.False(t, srv.SawTLS())
		assert.Len(t, srv.Messages(), 1)
	})

	t.Run("auto with STARTTLS upgrades", func(t *testing.T) {
		t.Parallel()

		srv := newScriptedServer(t, func(s *scriptedServer) { s.StartTLS = true })
		m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSAuto))

		require.NoError(t, m.Send(t.Context(), testMessage(t)))
		assert.True(t, srv.SawTLS())
	})
}

func TestMailer_Send_ImplicitTLS(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, func(s *scriptedServer) { s.Implicit = true })
	m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSImplicit))

	require.NoError(t, m.Send(t.Context(), testMessage(t)))
	assert.True(t, srv.SawTLS())
	assert.Len(t, srv.Messages(), 1)
}

func TestMailer_Send_Auth(t *testing.T) {
	t.Parallel()

	t.Run("valid credentials", func(t *testing.T) {
		t.Parallel()

		srv := newScriptedServer(t, func(s *scriptedServer) { s.StartTLS, s.RequireAuth = true, true })
		cfg := cfgFor(t, srv, smtp.TLSStartTLSRequired)
		cfg.Username, cfg.Password = "user", "secret"

		require.NoError(t, smtp.NewMailer(cfg).Send(t.Context(), testMessage(t)))
		assert.Equal(t, []string{"user"}, srv.Authenticated())
		assert.Len(t, srv.Messages(), 1)
	})

	t.Run("wrong credentials are permanent", func(t *testing.T) {
		t.Parallel()

		srv := newScriptedServer(t, func(s *scriptedServer) { s.StartTLS, s.RequireAuth = true, true })
		cfg := cfgFor(t, srv, smtp.TLSStartTLSRequired)
		cfg.Username, cfg.Password = "user", "wrong"

		err := smtp.NewMailer(cfg).Send(t.Context(), testMessage(t))
		var se *smtp.SendError
		require.ErrorAs(t, err, &se)
		assert.True(t, se.Permanent)
		assert.Empty(t, srv.Messages())
	})

	t.Run("required but none supplied", func(t *testing.T) {
		t.Parallel()

		srv := newScriptedServer(t, func(s *scriptedServer) { s.RequireAuth = true })
		err := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone)).Send(t.Context(), testMessage(t))
		require.Error(t, err)
		assert.Empty(t, srv.Messages())
	})
}

func TestMailer_Send_ConfigTimeout(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, func(s *scriptedServer) { s.Delays["RCPT"] = 2 * time.Second })
	cfg := cfgFor(t, srv, smtp.TLSNone)
	cfg.Timeout = 200 * time.Millisecond

	start := time.Now()
	err := smtp.NewMailer(cfg).Send(t.Context(), testMessage(t))
	require.Error(t, err)
	assert.Less(t, time.Since(start), time.Second)

	var se *smtp.SendError
	require.ErrorAs(t, err, &se)
	assert.False(t, se.Permanent)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestMailer_Send_ContextCancel(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, func(s *scriptedServer) { s.Delays["RCPT"] = 2 * time.Second })
	m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone))

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(150*time.Millisecond, cancel)

	start := time.Now()
	err := m.Send(ctx, testMessage(t))
	require.Error(t, err)
	assert.Less(t, time.Since(start), time.Second)
	require.ErrorIs(t, err, context.Canceled)

	var se *smtp.SendError
	require.ErrorAs(t, err, &se)
	assert.False(t, se.Permanent)
}

func TestMailer_Send_ContextDeadline(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, func(s *scriptedServer) { s.Delays["RCPT"] = 2 * time.Second })
	m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone))

	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()

	err := m.Send(ctx, testMessage(t))
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestMailer_Send_AlreadyCancelledContextDoesNotDial(t *testing.T) {
	t.Parallel()

	srv := newScriptedServer(t, nil)
	m := smtp.NewMailer(cfgFor(t, srv, smtp.TLSNone))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := m.Send(ctx, testMessage(t))
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, srv.Messages())
}

func TestConfig_Validate(t *testing.T) {
	t.Parallel()

	from := mustAddr(t, addrDefaultFrom, "")
	valid := smtp.Config{
		Logger:    nil,
		TLSConfig: nil, From: from, Host: "smtp.example.com", Username: "u", Password: "p",
		LocalName: "", Port: 587, Timeout: 0, TLS: smtp.TLSStartTLSRequired,
	}

	tests := []struct {
		mutate func(*smtp.Config)
		want   error
		name   string
	}{
		{func(*smtp.Config) {}, nil, "valid"},
		{func(c *smtp.Config) { c.Host = "" }, smtp.ErrNoHost, "no host"},
		{func(c *smtp.Config) { c.Port = 0 }, smtp.ErrInvalidPort, "port zero"},
		{func(c *smtp.Config) { c.Port = 70000 }, smtp.ErrInvalidPort, "port too large"},
		{func(c *smtp.Config) { c.From = email.Address{} }, smtp.ErrNoFrom, "no from"},
		{func(c *smtp.Config) { c.Password = "" }, smtp.ErrNoCredentials, "no password"},
		{func(c *smtp.Config) { c.Username = "" }, smtp.ErrNoCredentials, "no username"},
		{func(c *smtp.Config) { c.TLS = smtp.TLSMode(9) }, smtp.ErrInvalidTLSMode, "bad tls mode"},
		{func(c *smtp.Config) { c.Timeout = -1 }, smtp.ErrInvalidTimeout, "negative timeout"},
		{
			func(c *smtp.Config) { c.TLS, c.Username, c.Password = smtp.TLSNone, "", "" },
			nil, "none needs no credentials",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := valid
			tt.mutate(&cfg)
			err := cfg.Validate()
			if tt.want == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestConfig_Validate_JoinsAllProblems(t *testing.T) {
	t.Parallel()

	err := smtp.Config{
		Logger:    nil,
		TLSConfig: nil, From: email.Address{}, Host: "", Username: "", Password: "",
		LocalName: "", Port: 0, Timeout: 0, TLS: smtp.TLSAuto,
	}.Validate()
	for _, want := range []error{smtp.ErrNoHost, smtp.ErrInvalidPort, smtp.ErrNoFrom, smtp.ErrNoCredentials} {
		assert.ErrorIs(t, err, want)
	}
}

func TestTLSMode_String(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "TLSAuto", smtp.TLSAuto.String())
	assert.Equal(t, "TLSStartTLSRequired", smtp.TLSStartTLSRequired.String())
	assert.Equal(t, "TLSImplicit", smtp.TLSImplicit.String())
	assert.Equal(t, "TLSNone", smtp.TLSNone.String())
	assert.Equal(t, "TLSMode(7)", smtp.TLSMode(7).String())
}
