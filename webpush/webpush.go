// Package webpush delivers Web Push notifications to browser push
// subscriptions. It provides the Sender and SubscriptionStore ports and the
// Subscription/Notification payload shared by all adapters. The domain has
// no external dependencies — only adapters may import third-party libs.
package webpush

import (
	"context"
	"errors"
	"net/url"
	"strings"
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

// UserEndpointDeleter is an optional SubscriptionStore capability: removing a
// subscription only when it belongs to userID. Prefer it over DeleteByEndpoint
// when pruning, since another user may have taken over the endpoint (see
// Save) between loading and deleting. The postgres store implements it.
type UserEndpointDeleter interface {
	// DeleteByUserAndEndpoint removes the subscription with the given endpoint
	// if, and only if, it is owned by userID. A missing row is not an error.
	DeleteByUserAndEndpoint(ctx context.Context, userID, endpoint string) error
}

// UserDeleter is an optional SubscriptionStore capability: removing every
// subscription a user has, such as when their account is deleted. The
// postgres store implements it.
type UserDeleter interface {
	// DeleteByUserID removes all subscriptions owned by userID.
	DeleteByUserID(ctx context.Context, userID string) error
}

// Subscription is one browser/device's push registration, as returned by
// PushManager.subscribe() on the client.
type Subscription struct {
	// CreatedAt is set by the store; ignored by Save.
	CreatedAt time.Time
	// ExpiresAt is PushSubscription.expirationTime, when the browser provides
	// one. The zero value means unset.
	ExpiresAt time.Time
	ID        string
	UserID    string
	Endpoint  string
	Auth      string
	P256dh    string
	// UserAgent identifies the browser/device that registered, to tell a
	// user's devices apart. Empty means unset.
	UserAgent string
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
	// ErrInvalidEndpoint is returned by Validate when Subscription.Endpoint is
	// not an absolute https URL with a host. Push services are always https.
	ErrInvalidEndpoint = errors.New("webpush: subscription endpoint must be an https URL")
	// ErrEndpointForbidden is reported by a Sender that refused to connect to an
	// endpoint resolving to a loopback, private, link-local or otherwise
	// non-public address (SSRF protection).
	ErrEndpointForbidden = errors.New("webpush: endpoint resolves to a non-public address")
	// ErrEndpointNotAllowed is reported by a Sender whose host allowlist does
	// not include the endpoint's host.
	ErrEndpointNotAllowed = errors.New("webpush: endpoint host is not allowed")
	// ErrPayloadTooLarge is reported by a Sender when the encoded notification
	// exceeds MaxPayloadSize. No push service accepts it.
	ErrPayloadTooLarge = errors.New("webpush: notification payload is too large")
	// ErrSubscriptionGone is returned by a Sender when the push service says the
	// subscription no longer exists (HTTP 404 or 410): the user unsubscribed, the
	// browser expired it, or the endpoint was never valid. It will never
	// succeed again, so the caller should drop it with
	// SubscriptionStore.DeleteByEndpoint instead of retrying.
	ErrSubscriptionGone = errors.New("webpush: subscription is gone")
)

// MaxPayloadSize is the largest JSON-encoded Notification, in bytes, that fits
// in one Web Push message. RFC 8030 guarantees push services accept a 4096
// byte body; RFC 8291 (aes128gcm) spends 103 of those on the content-coding
// header, padding delimiter and authentication tag, leaving 3993.
const MaxPayloadSize = 3993

// Validate checks that sub has the minimum fields required to send to it: an
// https endpoint URL with a host, and both keys.
func (s Subscription) Validate() error {
	var errs []error
	switch {
	case s.Endpoint == "":
		errs = append(errs, ErrNoEndpoint)
	case !isHTTPSURL(s.Endpoint):
		errs = append(errs, ErrInvalidEndpoint)
	}
	if s.Auth == "" || s.P256dh == "" {
		errs = append(errs, ErrNoKeys)
	}
	return errors.Join(errs...)
}

// isHTTPSURL reports whether raw is an absolute https URL with a host and no
// embedded credentials.
func isHTTPSURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, "https") && u.Hostname() != ""
}
