// Package email delivers email messages. It provides the Mailer interface,
// the Message payload, and the Address value object shared by all adapters.
// Its only third-party import is golang.org/x/net/idna, used by NewAddress.
package email

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode"

	"golang.org/x/net/idna"
	"golang.org/x/text/unicode/norm"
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
	// MessageID optionally fixes the Message-ID header, in "<id@domain>" form
	// with no whitespace or control characters. The zero value lets the
	// adapter generate a fresh one on every Send.
	//
	// A Send that fails with a connection reset or timeout after the DATA
	// terminator is ambiguous: the server may already have accepted the
	// message. A retry of such a failure can then deliver a duplicate. Supply
	// the same MessageID on every attempt of one logical message so receivers
	// can deduplicate.
	MessageID string
	To        []Address
	CC        []Address
	BCC       []Address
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
	// ErrInvalidMessageID is returned by Validate when Message.MessageID is set but is
	// not of the form "<id@domain>" or contains whitespace or control characters.
	ErrInvalidMessageID = errors.New("email: MessageID must be of the form <id@domain> without whitespace")
	// ErrNonASCIIAddress is returned by NewAddress when the local part is not ASCII
	// (SMTPUTF8 is not supported) or the domain cannot be converted to ASCII (IDNA).
	ErrNonASCIIAddress = errors.New("email: address must be ASCII (IDN domains become punycode)")
	// ErrNotBareAddress is returned by CanonicalAddress for a valid address that
	// carries an RFC 5322 decoration (a display name, a comment, a quoted local
	// part): the canonical form is only defined for a bare address.
	ErrNotBareAddress = errors.New("email: address has a display name, a comment or a quoted local part")
)

// NewAddress returns a validated Address or an error if addr is malformed.
// addr may be a bare address ("user@example.com") or an RFC 5322 name-addr
// ("User <user@example.com>"); the parsed address is stored, never the raw
// input. name, when non-empty, takes precedence over a display name embedded
// in addr.
//
// SMTPUTF8 is not supported: a non-ASCII local part is rejected with
// ErrNonASCIIAddress, and an internationalized domain ("bücher.de") is
// converted to its IDNA punycode form ("xn--bcher-kva.de"), or rejected with
// ErrNonASCIIAddress if it is not a valid IDN.
func NewAddress(addr, name string) (Address, error) {
	parsed, err := mail.ParseAddress(addr)
	if err != nil {
		return Address{}, fmt.Errorf("invalid email address %q: %w", addr, err)
	}
	if name == "" {
		name = parsed.Name
	}
	ascii, err := toASCIIAddress(parsed.Address)
	if err != nil {
		return Address{}, err
	}
	return Address{name: name, email: ascii}, nil
}

// CanonicalAddress returns the canonical form of a bare address: surrounding
// whitespace removed, Unicode composed (NFC), the domain in ASCII (IDNA) and
// everything lower-cased. It is the form to store and compare — an account key,
// a recipient list — not the delivery form: a display name, a comment or a
// quoted local part is rejected with ErrNotBareAddress, so NewAddress stays the
// parser for those. A non-ASCII local part is rejected as in NewAddress.
func CanonicalAddress(raw string) (string, error) {
	clean := strings.ToLower(norm.NFC.String(strings.TrimSpace(raw)))
	if strings.ContainsAny(clean, `<>()",;`) || strings.ContainsFunc(clean, unicode.IsSpace) {
		return "", fmt.Errorf("%w: %q", ErrNotBareAddress, raw)
	}
	addr, err := NewAddress(clean, "")
	if err != nil {
		return "", err
	}

	return strings.ToLower(addr.email), nil
}

// toASCIIAddress rejects a non-ASCII local part and converts a non-ASCII
// domain to punycode.
func toASCIIAddress(addr string) (string, error) {
	at := strings.LastIndexByte(addr, '@')
	local, domain := addr[:at], addr[at+1:]
	if !isASCII(local) {
		return "", fmt.Errorf("%w: non-ASCII local part in %q", ErrNonASCIIAddress, addr)
	}
	if isASCII(domain) {
		return addr, nil
	}
	conv, err := idna.Lookup.ToASCII(domain)
	if err != nil {
		return "", fmt.Errorf("%w: domain %q: %w", ErrNonASCIIAddress, domain, err)
	}
	return local + "@" + conv, nil
}

const (
	asciiLimit = 0x80
	asciiDEL   = 0x7f
)

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= asciiLimit {
			return false
		}
	}
	return true
}

// validMessageID reports whether id is "<local@domain>" with printable ASCII
// only, exactly one "@" and no angle brackets or spaces inside.
func validMessageID(id string) bool {
	inner, ok := strings.CutPrefix(id, "<")
	if !ok {
		return false
	}
	inner, ok = strings.CutSuffix(inner, ">")
	if !ok || strings.ContainsFunc(inner, invalidMessageIDRune) {
		return false
	}
	local, domain, ok := strings.Cut(inner, "@")
	return ok && local != "" && domain != "" && !strings.Contains(domain, "@")
}

func invalidMessageIDRune(r rune) bool {
	return r <= ' ' || r >= asciiDEL || r == '<' || r == '>'
}

// Addr returns the bare address ("user@example.com"), never the display name
// and never the RFC 5322 form String returns.
func (a Address) Addr() string {
	return a.email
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
// It returns ErrNoRecipients, ErrNoBody and/or ErrInvalidMessageID as appropriate,
// joined via errors.Join.
func (m Message) Validate() error {
	var errs []error
	if len(m.To) == 0 {
		errs = append(errs, ErrNoRecipients)
	}
	if m.HTML == "" && m.Text == "" {
		errs = append(errs, ErrNoBody)
	}
	if m.MessageID != "" && !validMessageID(m.MessageID) {
		errs = append(errs, ErrInvalidMessageID)
	}
	return errors.Join(errs...)
}
