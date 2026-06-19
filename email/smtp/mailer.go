// Package smtp delivers email via SMTP for production use.
// It connects using STARTTLS (port 587) or implicit TLS (port 465).
package smtp

import (
	"context"
	"errors"
	"fmt"
	"net/textproto"

	email "github.com/ralvarezdev/email"
	gomail "gopkg.in/gomail.v2"
)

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

// Config holds the SMTP connection parameters.
type Config struct {
	Host     string        // SMTP server hostname
	Port     int           // 587 for STARTTLS, 465 for implicit TLS
	Username string        // SMTP authentication username
	Password string        // SMTP authentication password
	From     email.Address // default sender when Message.From is zero
}

// SendError wraps an SMTP transmission error and indicates whether it is permanent.
// Permanent errors (SMTP 5xx) should not be retried; transient errors (4xx) may be.
type SendError struct {
	// Permanent reports whether the server rejected the message with a 5xx code.
	// A false value indicates a transient 4xx failure that may succeed on retry.
	Permanent bool
	// Err is the underlying error returned by the SMTP server.
	Err error
}

// Error implements the error interface.
func (e *SendError) Error() string { return fmt.Sprintf("smtp: send failed: %v", e.Err) }

// Unwrap returns the underlying SMTP error for use with errors.Is and errors.As.
func (e *SendError) Unwrap() error { return e.Err }

// Mailer delivers messages via SMTP. Construct with NewMailer.
type Mailer struct {
	cfg    Config
	dialer *gomail.Dialer
}

// NewMailer constructs a Mailer from cfg. The dialer is initialised but no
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
		return err
	}

	from := msg.From
	if from.IsZero() {
		from = m.cfg.From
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

	if err := m.dialer.DialAndSend(gm); err != nil {
		return &SendError{Err: err, Permanent: isPermanent(err)}
	}
	return nil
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
