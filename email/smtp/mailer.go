// Package smtp delivers email via SMTP for production use.
// It connects using STARTTLS (port 587) or implicit TLS (port 465); see
// Config.TLS for the available transport security modes.
package smtp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"time"

	gomail "github.com/wneessen/go-mail"

	email "github.com/ralvarezdev/email"
)

// TLSMode selects how the connection to the SMTP server is secured.
type TLSMode int

const (
	// TLSAuto is the zero value. Port 465 uses implicit TLS; every other port
	// uses opportunistic STARTTLS (upgrade when the server offers it, continue
	// in plaintext otherwise). Prefer TLSStartTLSRequired in production.
	TLSAuto TLSMode = iota
	// TLSStartTLSRequired connects in plaintext and requires a STARTTLS
	// upgrade; Send fails if the server does not offer it.
	TLSStartTLSRequired
	// TLSImplicit wraps the connection in TLS from the first byte (SMTPS),
	// whatever the port.
	TLSImplicit
	// TLSNone never uses TLS. Only for local development and trusted networks.
	TLSNone
)

// Config holds the SMTP connection parameters.
type Config struct {
	// TLSConfig optionally customizes TLS (root CAs, minimum version). When
	// nil, system roots are used and ServerName is Host. When set and its
	// ServerName is empty, Host is used. It is cloned; later mutation by the
	// caller has no effect.
	TLSConfig *tls.Config
	// From is the default sender used when Message.From is the zero value.
	// This substitution is specific to this adapter; logger and memory do
	// not apply an equivalent default.
	From     email.Address
	Host     string
	Username string
	Password string
	// LocalName is the name announced in EHLO/HELO. Zero means "localhost".
	LocalName string
	Port      int
	// Timeout bounds dialing and, as a context deadline, each whole Send call.
	// Zero means DefaultTimeout.
	Timeout time.Duration
	// TLS selects the transport security mode. Zero is TLSAuto.
	TLS TLSMode
}

// SendError wraps an SMTP transmission error and indicates whether it is permanent.
// Permanent errors (SMTP 5xx) should not be retried; transient errors (4xx,
// network failures, context cancellation or deadline) may be.
//
// Because the exported field is named Permanent, a method of that name cannot
// exist; use IsPermanent or Temporary, or depend on email.Classified.
type SendError struct {
	Err       error
	Permanent bool
}

// Mailer delivers messages via SMTP. Construct with NewMailer. It is safe for
// concurrent use: every Send uses its own connection.
type Mailer struct {
	cfg Config
}

// Sentinel errors returned (joined) by Config.Validate.
var (
	ErrNoHost         = errors.New("smtp: Host must not be empty")
	ErrInvalidPort    = errors.New("smtp: Port must be between 1 and 65535")
	ErrNoFrom         = errors.New("smtp: From must be set")
	ErrNoCredentials  = errors.New("smtp: Username and Password are required unless TLS is TLSNone")
	ErrInvalidTLSMode = errors.New("smtp: unknown TLS mode")
	ErrInvalidTimeout = errors.New("smtp: Timeout must not be negative")
)

const (
	// DefaultTimeout is used when Config.Timeout is zero.
	DefaultTimeout = 30 * time.Second

	portImplicitTLS        = 465
	portMax                = 65535
	smtpPermanentThreshold = 500
	defaultLocalName       = "localhost"

	mimeTextPlain = "text/plain"
	mimeTextHTML  = "text/html"
)

// String returns the mode name.
func (t TLSMode) String() string {
	switch t {
	case TLSAuto:
		return "TLSAuto"
	case TLSStartTLSRequired:
		return "TLSStartTLSRequired"
	case TLSImplicit:
		return "TLSImplicit"
	case TLSNone:
		return "TLSNone"
	default:
		return fmt.Sprintf("TLSMode(%d)", int(t))
	}
}

// Validate reports every problem with cfg, joined via errors.Join: Host must
// be set, Port within 1..65535, From set, Username and Password set unless TLS
// is TLSNone, TLS a known mode and Timeout non-negative. NewMailer does not
// call it, so existing callers are unaffected; call it at startup.
func (c Config) Validate() error {
	checks := []struct {
		err error
		bad bool
	}{
		{ErrNoHost, c.Host == ""},
		{ErrInvalidPort, c.Port < 1 || c.Port > portMax},
		{ErrNoFrom, c.From.IsZero()},
		{ErrInvalidTLSMode, c.TLS < TLSAuto || c.TLS > TLSNone},
		{ErrNoCredentials, c.TLS != TLSNone && (c.Username == "" || c.Password == "")},
		{ErrInvalidTimeout, c.Timeout < 0},
	}
	var errs []error
	for _, check := range checks {
		if check.bad {
			errs = append(errs, check.err)
		}
	}
	return errors.Join(errs...)
}

// Error implements the error interface.
func (e *SendError) Error() string {
	return fmt.Sprintf("smtp: send failed: %v", e.Err)
}

// Unwrap returns the underlying SMTP error for use with errors.Is and errors.As.
func (e *SendError) Unwrap() error {
	return e.Err
}

// IsPermanent reports whether the failure is permanent (SMTP 5xx) and must
// not be retried. It implements email.Classified.
func (e *SendError) IsPermanent() bool {
	return e.Permanent
}

// Temporary reports whether the failure is transient and the send may be retried.
func (e *SendError) Temporary() bool {
	return !e.Permanent
}

// NewMailer constructs a Mailer from cfg. No connection is opened until Send
// is called.
func NewMailer(cfg Config) *Mailer {
	return &Mailer{cfg: cfg}
}

// Send validates msg, builds a MIME multipart/alternative message, and delivers
// it via the configured SMTP server. The dial and the whole exchange honor ctx
// cancellation and deadline, additionally bounded by Config.Timeout. Failures
// are returned as *SendError; context errors and network errors are transient.
func (m *Mailer) Send(ctx context.Context, msg email.Message) error {
	if err := msg.Validate(); err != nil {
		return fmt.Errorf("smtp: validation failed: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return &SendError{Err: err, Permanent: false}
	}

	gm, err := buildMessage(msg, m.cfg)
	if err != nil {
		return fmt.Errorf("smtp: build message: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, m.timeout())
	defer cancel()

	client, err := newClient(ctx, m.cfg)
	if err != nil {
		return fmt.Errorf("smtp: configure client: %w", err)
	}

	if err := client.DialAndSendWithContext(ctx, gm); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil && !errors.Is(err, ctxErr) {
			err = errors.Join(err, ctxErr)
		}
		return &SendError{Err: err, Permanent: isPermanent(err)}
	}
	return nil
}

func (m *Mailer) timeout() time.Duration {
	if m.cfg.Timeout == 0 {
		return DefaultTimeout
	}
	return m.cfg.Timeout
}

// newClient translates cfg into a go-mail client. The connection it dials is
// closed as soon as ctx is done, which is what makes cancellation and the
// overall deadline effective while the SMTP exchange is in progress (go-mail
// itself only honors ctx while dialing).
func newClient(ctx context.Context, cfg Config) (*gomail.Client, error) {
	timeout := DefaultTimeout
	if cfg.Timeout != 0 {
		timeout = cfg.Timeout
	}
	localName := cfg.LocalName
	if localName == "" {
		localName = defaultLocalName
	}
	implicit := cfg.TLS == TLSImplicit || cfg.TLS == TLSAuto && cfg.Port == portImplicitTLS
	tlsCfg := tlsConfig(cfg)

	opts := []gomail.Option{
		gomail.WithPort(cfg.Port),
		gomail.WithTimeout(timeout),
		gomail.WithHELO(localName),
		gomail.WithTLSConfig(tlsCfg),
		gomail.WithDialContextFunc(dialer(ctx, implicit, tlsCfg)),
		gomail.WithTLSPolicy(tlsPolicy(cfg, implicit)),
	}
	if cfg.Username != "" {
		opts = append(
			opts,
			gomail.WithUsername(cfg.Username),
			gomail.WithPassword(cfg.Password),
			authOption(cfg, implicit),
		)
	}

	client, err := gomail.NewClient(cfg.Host, opts...)
	if err != nil {
		return nil, fmt.Errorf("new client: %w", err)
	}
	return client, nil
}

func tlsConfig(cfg Config) *tls.Config {
	if cfg.TLSConfig == nil {
		return &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12} //nolint:exhaustruct // stdlib struct
	}
	tlsCfg := cfg.TLSConfig.Clone()
	if tlsCfg.ServerName == "" {
		tlsCfg.ServerName = cfg.Host
	}
	return tlsCfg
}

// tlsPolicy maps cfg to a go-mail STARTTLS policy. With a custom dial function
// go-mail cannot tell an implicit-TLS connection is already encrypted, so
// implicit TLS is expressed as "no STARTTLS".
func tlsPolicy(cfg Config, implicit bool) gomail.TLSPolicy {
	switch {
	case implicit, cfg.TLS == TLSNone:
		return gomail.NoTLS
	case cfg.TLS == TLSStartTLSRequired:
		return gomail.TLSMandatory
	default:
		return gomail.TLSOpportunistic
	}
}

// authOption picks the authentication strategy. PLAIN and LOGIN are only
// used over an encrypted connection, except with TLSNone where the caller has
// opted out of transport security.
func authOption(cfg Config, implicit bool) gomail.Option {
	switch {
	case implicit:
		return gomail.WithOpportunisticSMTPAuth(
			gomail.SMTPAuthSCRAMSHA256, gomail.SMTPAuthSCRAMSHA1, gomail.SMTPAuthCramMD5,
			gomail.SMTPAuthPlain, gomail.SMTPAuthLogin)
	case cfg.TLS == TLSNone:
		return gomail.WithOpportunisticSMTPAuth(
			gomail.SMTPAuthSCRAMSHA256, gomail.SMTPAuthSCRAMSHA1, gomail.SMTPAuthCramMD5,
			gomail.SMTPAuthPlainNoEnc, gomail.SMTPAuthLoginNoEnc)
	default:
		return gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover)
	}
}

// dialer returns a go-mail dial function that optionally wraps the connection
// in TLS and closes it once ctx is done. The returned conn is left unwrapped so
// the SMTP client still recognizes a *tls.Conn.
func dialer(ctx context.Context, implicit bool, tlsCfg *tls.Config) gomail.DialContextFunc {
	return func(dialCtx context.Context, network, addr string) (net.Conn, error) {
		var (
			nd   net.Dialer
			conn net.Conn
			err  error
		)
		if implicit {
			conn, err = (&tls.Dialer{NetDialer: &nd, Config: tlsCfg}).DialContext(dialCtx, network, addr)
		} else {
			conn, err = nd.DialContext(dialCtx, network, addr)
		}
		if err != nil {
			return nil, fmt.Errorf("dial %s: %w", addr, err)
		}
		context.AfterFunc(ctx, func() { _ = conn.Close() })
		return conn, nil
	}
}

// buildMessage translates msg into a go-mail message ready for delivery,
// applying cfg.From as the sender when msg.From is the zero value.
func buildMessage(msg email.Message, cfg Config) (*gomail.Msg, error) {
	from := msg.From
	if from.IsZero() {
		from = cfg.From
	}

	gm := gomail.NewMsg(gomail.WithNoDefaultUserAgent())
	headers := []struct {
		header gomail.AddrHeader
		values []string
	}{
		{gomail.HeaderFrom, []string{from.String()}},
		{gomail.HeaderTo, toStrings(msg.To)},
		{gomail.HeaderCc, toStrings(msg.CC)},
		{gomail.HeaderBcc, toStrings(msg.BCC)},
	}
	if msg.ReplyTo != nil {
		headers = append(headers, struct {
			header gomail.AddrHeader
			values []string
		}{gomail.HeaderReplyTo, []string{msg.ReplyTo.String()}})
	}
	for _, h := range headers {
		if len(h.values) == 0 {
			continue
		}
		if err := gm.SetAddrHeader(h.header, h.values...); err != nil {
			return nil, fmt.Errorf("%s: %w", h.header, err)
		}
	}
	gm.Subject(msg.Subject)
	setBody(gm, msg)

	return gm, nil
}

func setBody(gm *gomail.Msg, msg email.Message) {
	switch {
	case msg.Text != "" && msg.HTML != "":
		gm.SetBodyString(mimeTextPlain, msg.Text)
		gm.AddAlternativeString(mimeTextHTML, msg.HTML)
	case msg.Text != "":
		gm.SetBodyString(mimeTextPlain, msg.Text)
	default:
		gm.SetBodyString(mimeTextHTML, msg.HTML)
	}
}

func toStrings(addrs []email.Address) []string {
	s := make([]string, len(addrs))
	for i, a := range addrs {
		s[i] = a.String()
	}
	return s
}

// isPermanent reports whether err is an SMTP 5xx reply. Everything else —
// 4xx replies, network errors, context errors — is transient.
func isPermanent(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if _, ok := errors.AsType[net.Error](err); ok {
		return false
	}
	if te, ok := errors.AsType[*textproto.Error](err); ok {
		return te.Code >= smtpPermanentThreshold
	}
	if se, ok := errors.AsType[*gomail.SendError](err); ok {
		return se.ErrorCode() >= smtpPermanentThreshold
	}
	return false
}
