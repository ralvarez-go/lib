// Package memory provides a test Mailer that captures messages in-memory.
// It has no external dependencies and is safe to use in any test.
package memory

import (
	"context"
	"fmt"
	"sync"

	email "github.com/ralvarezdev/email"
)

// Mailer captures every sent Message for assertion in tests. It satisfies email.Mailer.
type Mailer struct {
	sent []email.Message
	mu   sync.Mutex
}

// NewMailer constructs an empty Mailer ready for use.
func NewMailer() *Mailer {
	return &Mailer{sent: nil, mu: sync.Mutex{}}
}

// Send validates msg and appends it to the captured message list. Unlike
// smtp, msg.From is captured as-is — no default sender is substituted.
func (m *Mailer) Send(ctx context.Context, msg email.Message) error {
	if err := msg.Validate(); err != nil {
		return fmt.Errorf("memory: validation failed: %w", err)
	}
	m.mu.Lock()
	m.sent = append(m.sent, msg)
	m.mu.Unlock()
	return nil
}

// Sent returns a copy of all messages delivered since construction or the last Reset.
func (m *Mailer) Sent() []email.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]email.Message, len(m.sent))
	copy(out, m.sent)
	return out
}

// Reset clears the captured messages.
func (m *Mailer) Reset() {
	m.mu.Lock()
	m.sent = m.sent[:0]
	m.mu.Unlock()
}
