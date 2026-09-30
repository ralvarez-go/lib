// Package email delivers email messages. It provides the Mailer interface,
// the Message payload, and the Address value object shared by all adapters.
// It has no external dependencies — only adapters may import third-party libs.
package email

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
)

// Mailer delivers email messages.
type Mailer interface {
	Send(ctx context.Context, msg Message) error
}

// Address is a validated email address. Construct with NewAddress; never use
// a raw string where Address is expected.
type Address struct {
	name  string
	email string
}

// Message is the complete payload passed to Mailer.Send.
// At least one of HTML or Text must be non-empty, and To must contain at least one Address.
// Text is used as a plaintext fallback when HTML is also set.
//
// If From is the zero value, some adapters substitute their own configured
// default sender (see smtp.Config.From) while others do not; this
// substitution is not guaranteed across adapters. Construct From explicitly
// unless the specific adapter's default-sender behavior is documented.
type Message struct {
	ReplyTo *Address
	From    Address
	Subject string
	HTML    string
	Text    string
	To      []Address
	CC      []Address
	BCC     []Address
}

// Classified is implemented by delivery errors that report whether retrying
// the same message can succeed. smtp.SendError implements it; consumers can
// depend on this interface instead of a concrete adapter error type:
//
//	var c email.Classified
//	if errors.As(err, &c) && !c.IsPermanent() { /* retry with backoff */ }
type Classified interface {
	// IsPermanent reports whether the failure is permanent and must not be retried.
	IsPermanent() bool
}

var (
	// ErrNoRecipients is returned by Validate when Message.To is empty.
	ErrNoRecipients = errors.New("email: To must contain at least one address")
	// ErrNoBody is returned by Validate when both Message.HTML and Message.Text are empty.
	ErrNoBody = errors.New("email: at least one of HTML or Text must be non-empty")
)

// NewAddress returns a validated Address or an error if addr is malformed.
// addr may be a bare address ("user@example.com") or an RFC 5322 name-addr
// ("User <user@example.com>"); the parsed address is stored, never the raw
// input. name, when non-empty, takes precedence over a display name embedded
// in addr.
func NewAddress(addr, name string) (Address, error) {
	parsed, err := mail.ParseAddress(addr)
	if err != nil {
		return Address{}, fmt.Errorf("invalid email address %q: %w", addr, err)
	}
	if name == "" {
		name = parsed.Name
	}
	return Address{name: name, email: parsed.Address}, nil
}

// String returns the RFC 5322 formatted address ("Name <email>" or "email").
func (a Address) String() string {
	ma := mail.Address{Name: a.name, Address: a.email}
	return ma.String()
}

// IsZero reports whether a is the zero value (unconstructed).
func (a Address) IsZero() bool {
	return a.email == ""
}

// Validate checks that msg satisfies the minimum requirements for delivery.
// It returns ErrNoRecipients and/or ErrNoBody as appropriate, joined via errors.Join.
func (m Message) Validate() error {
	var errs []error
	if len(m.To) == 0 {
		errs = append(errs, ErrNoRecipients)
	}
	if m.HTML == "" && m.Text == "" {
		errs = append(errs, ErrNoBody)
	}
	return errors.Join(errs...)
}
