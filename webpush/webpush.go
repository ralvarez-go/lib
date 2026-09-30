// Package webpush delivers Web Push notifications to browser push
// subscriptions. It provides the Sender and SubscriptionStore ports and the
// Subscription/Notification payload shared by all adapters. The domain has
// no external dependencies — only adapters may import third-party libs.
package webpush

import (
	"context"
	"errors"
	"time"
)

// Sender delivers a notification to one subscription. It returns nil only once
// the push service has accepted the notification, and an error wrapping
// ErrSubscriptionGone when the service reports the subscription is gone.
type Sender interface {
	Send(ctx context.Context, sub Subscription, n Notification) error
}

// SubscriptionStore persists browser push subscriptions.
type SubscriptionStore interface {
	// Save upserts sub, keyed on Endpoint — a browser may resubscribe with
	// the same endpoint after re-granting notification permission. ID is an
	// adapter-assigned storage detail; implementations ignore any value the
	// caller supplies and assign one on first insert.
	Save(ctx context.Context, sub Subscription) error

	// FindByUserID returns every subscription registered for userID, since a
	// user may have more than one device subscribed.
	FindByUserID(ctx context.Context, userID string) ([]Subscription, error)

	// DeleteByEndpoint removes the subscription with the given endpoint.
	DeleteByEndpoint(ctx context.Context, endpoint string) error
}

// Subscription is one browser/device's push registration, as returned by
// PushManager.subscribe() on the client.
type Subscription struct {
	CreatedAt time.Time
	ID        string
	UserID    string
	Endpoint  string
	Auth      string
	P256dh    string
}

// Notification is the payload delivered to a subscription. URL is opened by
// the service worker's notificationclick handler when the user taps it.
type Notification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
}

var (
	// ErrNoEndpoint is returned by Validate when Subscription.Endpoint is empty.
	ErrNoEndpoint = errors.New("webpush: subscription endpoint is required")
	// ErrNoKeys is returned by Validate when Subscription.Auth or P256dh is empty.
	ErrNoKeys = errors.New("webpush: subscription auth and p256dh keys are required")
	// ErrSubscriptionGone is returned by a Sender when the push service says the
	// subscription no longer exists (HTTP 404 or 410): the user unsubscribed, the
	// browser expired it, or the endpoint was never valid. It will never
	// succeed again, so the caller should drop it with
	// SubscriptionStore.DeleteByEndpoint instead of retrying.
	ErrSubscriptionGone = errors.New("webpush: subscription is gone")
)

// Validate checks that sub has the minimum fields required to send to it.
func (s Subscription) Validate() error {
	var errs []error
	if s.Endpoint == "" {
		errs = append(errs, ErrNoEndpoint)
	}
	if s.Auth == "" || s.P256dh == "" {
		errs = append(errs, ErrNoKeys)
	}
	return errors.Join(errs...)
}
