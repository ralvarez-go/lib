// Package smtp delivers email via SMTP for production use.
// It connects using STARTTLS (port 587) or implicit TLS (port 465).
package smtp

import (
	"context"
	"errors"
	"fmt"
	"net/textproto"

	gomail "gopkg.in/gomail.v2"

	email "github.com/ralvarezdev/email"
)

// Config holds the SMTP connection parameters.
type Config struct {
	// From is the default sender used when Message.From is the zero value.
	// This substitution is specific to this adapter; logger and memory do
	// not apply an equivalent default.
	From     email.Address
	Host     string
	Username string
	Password string
	Port     int
}

// SendError wraps an SMTP transmission error and indicates whether it is permanent.
// Permanent errors (SMTP 5xx) should not be retried; transient errors (4xx) may be.
type SendError struct {
	Err       error
	Permanent bool
}

// Mailer delivers messages via SMTP. Construct with NewMailer.
type Mailer struct {
	dialer *gomail.Dialer
	cfg    Config
}

const (
	portImplicitTLS        = 465
	smtpPermanentThreshold = 500

	headerFrom    = "From"
	headerTo      = "To"
	headerCC      = "Cc"
	headerBCC     = "Bcc"
	headerReplyTo = "Reply-To"
	headerSubject = "Subject"

	mimeTextPlain = "text/plain"
	mimeTextHTML  = "text/html"
)

// Error implements the error interface.
func (e *SendError) Error() string {
	return fmt.Sprintf("smtp: send failed: %v", e.Err)
}

// Unwrap returns the underlying SMTP error for use with errors.Is and errors.As.
func (e *SendError) Unwrap() error {
	return e.Err
}

// NewMailer constructs a Mailer from cfg. The dialer is initialized but no
// connection is opened until Send is called.
func NewMailer(cfg Config) *Mailer {
	d := gomail.NewDialer(cfg.Host, cfg.Port, cfg.Username, cfg.Password)
	// Port 465 uses implicit TLS; all others attempt STARTTLS.
	d.SSL = cfg.Port == portImplicitTLS
	return &Mailer{cfg: cfg, dialer: d}
}

// Send validates msg, builds a MIME multipart/alternative message, and delivers
// it via the configured SMTP server. ctx is accepted for interface conformance;
// gomail does not propagate it through the dial/send cycle.
func (m *Mailer) Send(ctx context.Context, msg email.Message) error {
	if err := msg.Validate(); err != nil {
		return fmt.Errorf("smtp: validation failed: %w", err)
	}

	gm := buildMessage(msg, m.cfg)

	if err := m.dialer.DialAndSend(gm); err != nil {
		return &SendError{Err: err, Permanent: isPermanent(err)}
	}
	return nil
}

// buildMessage translates msg into a gomail.Message ready for delivery,
// applying cfg.From as the sender when msg.From is the zero value.
func buildMessage(msg email.Message, cfg Config) *gomail.Message {
	from := msg.From
	if from.IsZero() {
		from = cfg.From
	}

	gm := gomail.NewMessage()
	gm.SetHeader(headerFrom, from.String())
	gm.SetHeader(headerTo, toStrings(msg.To)...)

	if len(msg.CC) > 0 {
		gm.SetHeader(headerCC, toStrings(msg.CC)...)
	}
	if len(msg.BCC) > 0 {
		gm.SetHeader(headerBCC, toStrings(msg.BCC)...)
	}
	if msg.ReplyTo != nil {
		gm.SetHeader(headerReplyTo, msg.ReplyTo.String())
	}
	gm.SetHeader(headerSubject, msg.Subject)

	if msg.Text != "" {
		gm.SetBody(mimeTextPlain, msg.Text)
	}
	if msg.HTML != "" {
		if msg.Text != "" {
			gm.AddAlternative(mimeTextHTML, msg.HTML)
		} else {
			gm.SetBody(mimeTextHTML, msg.HTML)
		}
	}

	return gm
}

func toStrings(addrs []email.Address) []string {
	s := make([]string, len(addrs))
	for i, a := range addrs {
		s[i] = a.String()
	}
	return s
}

func isPermanent(err error) bool {
	var te *textproto.Error
	return errors.As(err, &te) && te.Code >= smtpPermanentThreshold
}
