// Package vapid delivers Web Push notifications via
// github.com/SherClockHolmes/webpush-go, authenticated with a VAPID keypair.
package vapid

import (
	"context"
	"encoding/json"
	"fmt"

	webpushgo "github.com/SherClockHolmes/webpush-go"

	"github.com/ralvarezdev/webpush"
)

// Config holds the VAPID keypair and JWT subject required to send.
type Config struct {
	// PublicKey and PrivateKey are the VAPID keypair — generate once with
	// webpushgo.GenerateVAPIDKeys(). PublicKey also ships to the frontend
	// (safe to expose); PrivateKey never leaves the backend.
	PublicKey  string
	PrivateKey string
	// Subscriber is the VAPID JWT `sub` claim ("mailto:you@example.com" or a
	// URL) — required, not optional. Chrome/FCM silently drop delivery
	// without it.
	Subscriber string
	// TTL is the push service TTL in seconds. Zero uses defaultTTL.
	TTL int
}

// Sender implements webpush.Sender.
type Sender struct {
	cfg Config
}

// defaultTTL is the push service TTL (seconds) applied when Config.TTL is unset.
const defaultTTL = 3600

// New constructs a Sender from cfg.
func New(cfg Config) *Sender {
	if cfg.TTL == 0 {
		cfg.TTL = defaultTTL
	}
	return &Sender{cfg: cfg}
}

// Send implements webpush.Sender.
func (s *Sender) Send(ctx context.Context, sub webpush.Subscription, n webpush.Notification) error {
	if err := sub.Validate(); err != nil {
		return fmt.Errorf("validate subscription: %w", err)
	}

	payload, err := json.Marshal(n)
	if err != nil {
		return fmt.Errorf("vapid: marshal notification: %w", err)
	}

	resp, err := webpushgo.SendNotificationWithContext(ctx, payload, &webpushgo.Subscription{
		Endpoint: sub.Endpoint,
		Keys:     webpushgo.Keys{Auth: sub.Auth, P256dh: sub.P256dh},
	}, &webpushgo.Options{
		VAPIDPublicKey:  s.cfg.PublicKey,
		VAPIDPrivateKey: s.cfg.PrivateKey,
		Subscriber:      s.cfg.Subscriber,
		TTL:             s.cfg.TTL,
	})
	if err != nil {
		return fmt.Errorf("vapid: send: %w", err)
	}
	defer resp.Body.Close()
	return nil
}
