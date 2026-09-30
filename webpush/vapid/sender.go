// Package vapid delivers Web Push notifications via
// github.com/SherClockHolmes/webpush-go, authenticated with a VAPID keypair.
package vapid

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	webpushgo "github.com/SherClockHolmes/webpush-go"

	"github.com/ralvarezdev/webpush"
)

// Config holds the VAPID keypair and JWT subject required to send, and the
// endpoint-safety settings. Only the keypair and Subscriber are required.
type Config struct {
	// HTTPClient, when set, replaces the default client entirely: Timeout,
	// AllowPrivateNetworks, the dial-time address guard and the redirect
	// refusal then no longer apply, so the caller owns those concerns.
	HTTPClient *http.Client
	// PublicKey and PrivateKey are the VAPID keypair — generate once with
	// GenerateKeys (or cmd/vapidgen). PublicKey also ships to the frontend
	// (safe to expose, see Sender.PublicKey); PrivateKey never leaves the
	// backend.
	PublicKey  string
	PrivateKey string
	// Subscriber is the VAPID JWT `sub` claim ("mailto:you@example.com" or a
	// URL) — required, not optional. Chrome/FCM silently drop delivery
	// without it.
	Subscriber string
	// AllowedHosts restricts endpoints to these hosts and their subdomains
	// ("fcm.googleapis.com" matches "fcm.googleapis.com" and
	// "x.fcm.googleapis.com", never "evilfcm.googleapis.com.example"). Empty
	// allows any public host.
	AllowedHosts []string
	// TTL is the push service TTL in seconds. Zero uses defaultTTL.
	TTL int
	// Timeout bounds one send, dial to last response byte, on the default
	// client. Zero uses defaultTimeout.
	Timeout time.Duration
	// AllowPrivateNetworks disables the dial-time refusal of loopback,
	// private, link-local and unspecified addresses. For tests and local
	// development only: with it set, a subscriber-supplied endpoint can make
	// the server call its own internal network.
	AllowPrivateNetworks bool
}

// Sender implements webpush.Sender.
type Sender struct {
	client *http.Client
	cfg    Config
}

const (
	// defaultTTL is the push service TTL (seconds) applied when Config.TTL is unset.
	defaultTTL = 3600
	// defaultTimeout is the per-send timeout applied when Config.Timeout is unset.
	defaultTimeout = 10 * time.Second
)

// New constructs a Sender from cfg.
func New(cfg Config) *Sender {
	if cfg.TTL == 0 {
		cfg.TTL = defaultTTL
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = defaultTimeout
	}

	client := cfg.HTTPClient
	if client == nil {
		client = newClient(cfg)
	}
	return &Sender{cfg: cfg, client: client}
}

// PublicKey returns the VAPID public key (base64url, uncompressed P-256 point)
// the browser passes as applicationServerKey to PushManager.subscribe().
func (s *Sender) PublicKey() string {
	return s.cfg.PublicKey
}

// Send implements webpush.Sender. It returns nil only when the push service
// accepts the notification (any 2xx). Every failure is a *webpush.SendError:
// a 404 or 410 wraps webpush.ErrSubscriptionGone, other statuses carry the
// status and the start of the response body, and Permanent/Temporary classify
// it for the caller.
func (s *Sender) Send(ctx context.Context, sub webpush.Subscription, n webpush.Notification) error {
	if err := s.preflight(sub); err != nil {
		return &webpush.SendError{Err: err}
	}

	payload, err := json.Marshal(n)
	if err != nil {
		return &webpush.SendError{Err: fmt.Errorf("vapid: marshal notification: %w", err)}
	}
	if len(payload) > webpush.MaxPayloadSize {
		return &webpush.SendError{Err: fmt.Errorf(
			"%w: %d bytes, limit %d", webpush.ErrPayloadTooLarge, len(payload), webpush.MaxPayloadSize,
		)}
	}

	resp, err := webpushgo.SendNotificationWithContext(ctx, payload, &webpushgo.Subscription{
		Endpoint: sub.Endpoint,
		Keys:     webpushgo.Keys{Auth: sub.Auth, P256dh: sub.P256dh},
	}, &webpushgo.Options{
		HTTPClient:      s.client,
		VAPIDPublicKey:  s.cfg.PublicKey,
		VAPIDPrivateKey: s.cfg.PrivateKey,
		Subscriber:      vapidSubscriber(s.cfg.Subscriber),
		TTL:             s.cfg.TTL,
	})
	if err != nil {
		return &webpush.SendError{Err: fmt.Errorf("vapid: send: %w", err)}
	}
	defer resp.Body.Close()
	return checkStatus(resp)
}

// preflight rejects a subscription before any network traffic: missing or
// malformed fields, or a host outside Config.AllowedHosts.
func (s *Sender) preflight(sub webpush.Subscription) error {
	if err := sub.Validate(); err != nil {
		return fmt.Errorf("validate subscription: %w", err)
	}
	if len(s.cfg.AllowedHosts) == 0 {
		return nil
	}

	u, err := url.Parse(sub.Endpoint)
	if err != nil {
		return fmt.Errorf("%w: %w", webpush.ErrInvalidEndpoint, err)
	}
	if !hostAllowed(u.Hostname(), s.cfg.AllowedHosts) {
		return fmt.Errorf("%w: %s", webpush.ErrEndpointNotAllowed, u.Hostname())
	}
	return nil
}

// hostAllowed reports whether host equals, or is a subdomain of, an entry of
// allowed, case-insensitively.
func hostAllowed(host string, allowed []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, a := range allowed {
		a = strings.ToLower(strings.Trim(a, "."))
		if a != "" && (host == a || strings.HasSuffix(host, "."+a)) {
			return true
		}
	}
	return false
}

// maxErrorBody caps how much of a push service's error body is read into the
// error message. Those bodies are short diagnostics, never payloads.
const maxErrorBody = 512

// checkStatus turns the push service's answer into an error. webpush-go hands
// back the response whatever its status, so without this a rejected send looks
// like a delivered one.
//
// 404 and 410 both mean the subscription is gone: RFC 8030 specifies 410, but
// FCM answers 404 for an unknown or expired registration.
func checkStatus(resp *http.Response) error {
	switch {
	case resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices:
		return nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return &webpush.SendError{
			StatusCode: resp.StatusCode,
			Err:        fmt.Errorf("vapid: push service answered %d: %w", resp.StatusCode, webpush.ErrSubscriptionGone),
		}
	default:
		// A failed read only leaves the message shorter.
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		se := &webpush.SendError{
			StatusCode: resp.StatusCode,
			Err: fmt.Errorf(
				"vapid: push service answered %d: %s", resp.StatusCode, strings.TrimSpace(string(body)),
			),
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
			se.RetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
		}
		return se
	}
}

// parseRetryAfter reads a Retry-After value, either delay-seconds or an
// HTTP-date (RFC 9110 section 10.2.3). Missing, malformed, negative or past
// values yield zero.
func parseRetryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.ParseUint(v, 10, 32); err == nil {
		return time.Duration(secs) * time.Second
	}
	if at, err := http.ParseTime(v); err == nil {
		return max(at.Sub(now), 0)
	}
	return 0
}

// vapidSubscriber strips a leading "mailto:" from subscriber, if present.
//
// webpush-go's VAPID JWT builder unconditionally prepends "mailto:" to any
// subscriber that isn't an "https:" URL, without checking for an existing
// "mailto:" prefix. Passing an already-prefixed value (as our own README
// example does) doubles it to "mailto:mailto:..." — a malformed `sub` claim
// that Chrome/FCM tolerate but that Apple's web push service rejects with a
// 403. Stripping the prefix here lets webpush-go re-add it exactly once.
func vapidSubscriber(subscriber string) string {
	return strings.TrimPrefix(subscriber, "mailto:")
}
