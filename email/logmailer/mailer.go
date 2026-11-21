// Package logmailer provides a Mailer that logs to slog instead of delivering.
// It requires no network connection or credentials, making it suitable for
// local development.
//
// WARNING: this adapter is for local development only. It logs the subject and
// a preview of the plain-text body, which in real flows contains secrets such
// as password-reset tokens and magic links. Never use it where logs are
// shipped or retained; lower the exposure with WithPreviewRunes(-1).
package logmailer

import (
	"context"
	"fmt"
	"log/slog"

	email "go.ralva.dev/lib/email"
)

const (
	textPreviewLen      = 200
	textPreviewEllipsis = "…"

	logKeyFrom        = "from"
	logKeyTo          = "to"
	logKeySubject     = "subject"
	logKeyTextPreview = "text_preview"
)

// Mailer logs email metadata via slog. It satisfies email.Mailer.
type Mailer struct {
	log     *slog.Logger
	preview int
}

// Option customizes a Mailer.
type Option func(*Mailer)

// WithPreviewRunes sets how many runes of Message.Text are logged. Zero keeps
// the default (200), a negative value disables the body preview entirely.
func WithPreviewRunes(n int) Option {
	return func(m *Mailer) { m.preview = n }
}

// NewMailer constructs a Mailer that emits structured log lines via log.
func NewMailer(log *slog.Logger, opts ...Option) *Mailer {
	m := &Mailer{log: log, preview: 0}
	for _, opt := range opts {
		opt(m)
	}
	return m
}

func (m *Mailer) previewRunes() int {
	if m.preview == 0 {
		return textPreviewLen
	}
	return m.preview
}

// Send validates msg and logs its metadata. HTML is never logged in full to
// avoid noisy output; Text is truncated to 200 runes by default (see
// WithPreviewRunes; never splitting a UTF-8 sequence). Unlike smtp, msg.From is logged as-is — no default sender is
// substituted.
func (m *Mailer) Send(ctx context.Context, msg email.Message) error {
	if err := msg.Validate(); err != nil {
		return fmt.Errorf("logger: validation failed: %w", err)
	}

	preview := ""
	if n := m.previewRunes(); n > 0 {
		preview = truncateRunes(msg.Text, n)
	}

	tos := make([]string, len(msg.To))
	for i, a := range msg.To {
		tos[i] = a.String()
	}

	m.log.InfoContext(ctx, "email skipped (logger adapter)",
		slog.String(logKeyFrom, msg.From.String()),
		slog.Any(logKeyTo, tos),
		slog.String(logKeySubject, msg.Subject),
		slog.String(logKeyTextPreview, preview),
	)
	return nil
}

// truncateRunes returns s cut to at most n runes, with an ellipsis appended
// when anything was dropped.
func truncateRunes(s string, n int) string {
	if len(s) <= n { // fewer bytes than n implies fewer runes
		return s
	}
	count := 0
	for i := range s {
		if count == n {
			return s[:i] + textPreviewEllipsis
		}
		count++
	}
	return s
}
