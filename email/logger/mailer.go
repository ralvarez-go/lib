// Package logger provides a Mailer that logs to slog instead of delivering.
// It requires no network connection or credentials, making it suitable for
// local development and staging environments.
package logger

import (
	"context"
	"fmt"
	"log/slog"

	email "github.com/ralvarezdev/email"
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
	log *slog.Logger
}

// NewMailer constructs a Mailer that emits structured log lines via log.
func NewMailer(log *slog.Logger) *Mailer {
	return &Mailer{log: log}
}

// Send validates msg and logs its metadata. HTML is never logged in full to
// avoid noisy output; Text is truncated to 200 characters. Unlike smtp,
// msg.From is logged as-is — no default sender is substituted.
func (m *Mailer) Send(ctx context.Context, msg email.Message) error {
	if err := msg.Validate(); err != nil {
		return fmt.Errorf("logger: validation failed: %w", err)
	}

	preview := msg.Text
	if len(preview) > textPreviewLen {
		preview = preview[:textPreviewLen] + textPreviewEllipsis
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
