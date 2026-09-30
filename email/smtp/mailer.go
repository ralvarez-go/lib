// Package smtp delivers email via SMTP for production use.
// It connects using STARTTLS (port 587) or implicit TLS (port 465); see
// Config.TLS for the available transport security modes.
//
// Error classification: a *SendError is permanent (email.Classified reports
// IsPermanent) for SMTP 5xx replies and for configuration errors that a retry
// cannot fix: TLS/x509 certificate verification failures, ErrTLSRequired
// (STARTTLS not offered where encryption is required), and go-mail's "no
// supported authentication mechanism" / plain-auth-refused errors. Network
// errors, 4xx replies, and context cancellation or deadline are transient.
//
// A transient failure after the DATA terminator (reset, timeout) is
// ambiguous: the server may have accepted the message. Set
// email.Message.MessageID so retries can be deduplicated by receivers.
package smtp

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/textproto"
	"strings"
	"sync"
	"time"

	gomail "github.com/wneessen/go-mail"

	email "github.com/ralvarezdev/email"
)

// TLSMode selects how the connection to the SMTP server is secured.
type TLSMode int

const (
	// TLSAuto is the zero value. Port 465 uses implicit TLS; every other port
	// uses opportunistic STARTTLS (upgrade when the server offers it, continue
	// in plaintext otherwise) when no credentials are configured. When
	// Username is set, encryption is required before authenticating: if the
	// connection did not end up encrypted (for example a man in the middle
	// stripped the STARTTLS capability) Send fails with ErrTLSRequired and no
	// AUTH command is sent. Without credentials the message is sent in
	// cleartext when STARTTLS is unavailable. Prefer TLSStartTLSRequired in
	// production.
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
	// Logger receives the NewMailer configuration warning. Nil means
	// slog.Default().
	Logger *slog.Logger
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

// ErrTLSRequired is wrapped by the error returned from Send when encryption is
// required (TLSStartTLSRequired, or TLSAuto with credentials) but the server
// did not offer STARTTLS, so nothing sensitive was sent. It is permanent.
var ErrTLSRequired = errors.New("smtp: STARTTLS required but not offered by the server")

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

// Warnings returns advisory, non-fatal configuration notes; Validate is
// unaffected. It currently recommends TLSStartTLSRequired when TLSAuto is used
// with credentials on a port other than the implicit-TLS port 465.
func (c Config) Warnings() []string {
	if c.TLS == TLSAuto && c.Username != "" && c.Port != portImplicitTLS {
		return []string{fmt.Sprintf(
			"smtp: TLSAuto with credentials on port %d is opportunistic; "+
				"use TLSStartTLSRequired (or TLSImplicit) in production", c.Port)}
	}
	return nil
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
// is called. It logs each Config.Warnings entry at warn level.
func NewMailer(cfg Config) *Mailer {
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	for _, w := range cfg.Warnings() {
		log.Warn("smtp: insecure configuration", slog.String("advice", w))
	}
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

	var guard connGuard
	defer guard.release()
	client, err := newClient(ctx, m.cfg, &guard)
	if err != nil {
		return fmt.Errorf("smtp: configure client: %w", err)
	}

	if err := client.DialAndSendWithContext(ctx, gm); err != nil {
		err = classifyTransportError(err)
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
func newClient(ctx context.Context, cfg Config, guard *connGuard) (*gomail.Client, error) {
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
		gomail.WithDialContextFunc(dialer(ctx, implicit, tlsCfg, guard)),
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
// implicit TLS is expressed as "no STARTTLS". TLSAuto with credentials is
// mandatory STARTTLS: authenticating (even with SCRAM or CRAM-MD5) over an
// unencrypted link would leak an offline-attackable transcript.
func tlsPolicy(cfg Config, implicit bool) gomail.TLSPolicy {
	switch {
	case implicit, cfg.TLS == TLSNone:
		return gomail.NoTLS
	case cfg.TLS == TLSStartTLSRequired, cfg.TLS == TLSAuto && cfg.Username != "":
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

// connGuard tracks the context.AfterFunc registrations that close dialed
// connections, so they can be stopped once the exchange is over.
type connGuard struct {
	stops []func() bool
	mu    sync.Mutex
}

func (g *connGuard) add(stop func() bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stops = append(g.stops, stop)
}

func (g *connGuard) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, stop := range g.stops {
		stop()
	}
	g.stops = nil
}

// dialer returns a go-mail dial function that optionally wraps the connection
// in TLS and closes it once ctx is done. The returned conn is left unwrapped so
// the SMTP client still recognizes a *tls.Conn.
func dialer(ctx context.Context, implicit bool, tlsCfg *tls.Config, guard *connGuard) gomail.DialContextFunc {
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
		guard.add(context.AfterFunc(ctx, func() { _ = conn.Close() }))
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
	if msg.MessageID != "" {
		gm.SetMessageIDWithValue(strings.TrimSuffix(strings.TrimPrefix(msg.MessageID, "<"), ">"))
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

// classifyTransportError wraps go-mail's untyped "STARTTLS mandatory but not
// supported" failure with ErrTLSRequired so callers and isPermanent can match it.
func classifyTransportError(err error) error {
	if strings.Contains(err.Error(), "does not support STARTTLS") {
		return fmt.Errorf("%w: %w", ErrTLSRequired, err)
	}
	return err
}

// isPermanent reports whether retrying err cannot succeed. Permanent: SMTP 5xx
// replies and configuration errors (certificate verification failures,
// ErrTLSRequired, no supported or refused authentication mechanism).
// Everything else (4xx replies, network errors, context errors, unknown
// errors) is transient.
func isPermanent(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if isConfigurationError(err) {
		return true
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

func isConfigurationError(err error) bool {
	for _, target := range []error{
		ErrTLSRequired, gomail.ErrNoSupportedAuthDiscovered,
		gomail.ErrPlainAuthNotSupported, gomail.ErrNoPreferredAuthMechanism,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return true
	}
	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); ok {
		return true
	}
	if _, ok := errors.AsType[x509.HostnameError](err); ok {
		return true
	}
	if _, ok := errors.AsType[x509.CertificateInvalidError](err); ok {
		return true
	}
	if _, ok := errors.AsType[x509.ConstraintViolationError](err); ok {
		return true
	}
	_, ok := errors.AsType[x509.InsecureAlgorithmError](err)
	return ok
}
