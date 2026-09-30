// Package webpush delivers Web Push notifications to browser push
// subscriptions. It provides the Sender and SubscriptionStore ports and the
// Subscription/Notification payload shared by all adapters. The domain has
// no external dependencies — only adapters may import third-party libs.
package webpush

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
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
	//
	// The endpoint is unique across users, so saving one that another user
	// owns transfers it to sub.UserID, replacing its keys. A user who submits
	// a victim's endpoint therefore cannot read anything: they can only make
	// the victim stop receiving notifications on that browser (denial of
	// service), because payloads are encrypted to the keys the browser
	// generated, which the attacker does not have. Applications should call
	// Save only with subscriptions obtained from the authenticated user's own
	// browser, and may reject the call when OwnerReader reports another owner.
	// Save returns an error wrapping ErrInvalidKeys for malformed keys.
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

// StaleDeleter is an optional SubscriptionStore capability: removing a
// subscription only if it still holds the keys sub carries. Notify prefers it
// when pruning, since between the push service answering 404/410 and the
// delete, the user may have re-saved the same endpoint with fresh keys
// (Save upserts), and that new registration must survive. The postgres store
// implements it.
type StaleDeleter interface {
	// DeleteStale removes the subscription with sub.Endpoint owned by
	// sub.UserID if, and only if, its stored Auth and P256dh still equal
	// sub's. A missing or changed row is not an error.
	DeleteStale(ctx context.Context, sub Subscription) error
}

// OwnerReader is an optional SubscriptionStore capability: reading who owns an
// endpoint. Applications can use it to reject a Save for an endpoint already
// owned by a different user instead of letting the upsert transfer it (see
// SubscriptionStore.Save). The postgres store implements it.
type OwnerReader interface {
	// Owner returns the user that owns endpoint. ok is false when no
	// subscription has that endpoint.
	Owner(ctx context.Context, endpoint string) (userID string, ok bool, err error)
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
	// ErrInvalidKeys is returned by Validate when Subscription.Auth or P256dh
	// is not base64url, or has the wrong shape: the auth secret must decode to
	// exactly 16 bytes, and p256dh to an uncompressed P-256 point (65 bytes,
	// 0x04 prefix) that lies on the curve. It is permanent: Notify prunes a
	// subscription that fails with it.
	ErrInvalidKeys = errors.New("webpush: subscription keys are malformed")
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
	switch {
	case s.Auth == "" || s.P256dh == "":
		errs = append(errs, ErrNoKeys)
	default:
		if err := validateKeys(s.Auth, s.P256dh); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

const (
	// authSecretSize is the length of a Web Push auth secret (RFC 8291).
	authSecretSize = 16
	// p256dhSize is the length of an uncompressed P-256 public key.
	p256dhSize = 65
)

// decodeKey decodes a base64url key, tolerating trailing "=" padding.
func decodeKey(s string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return nil, fmt.Errorf("decode base64url: %w", err)
	}
	return b, nil
}

// validateKeys checks the shape of a subscription's auth and p256dh keys.
func validateKeys(auth, p256dh string) error {
	secret, err := decodeKey(auth)
	if err != nil {
		return fmt.Errorf("%w: auth is not base64url: %w", ErrInvalidKeys, err)
	}
	if len(secret) != authSecretSize {
		return fmt.Errorf("%w: auth is %d bytes, want %d", ErrInvalidKeys, len(secret), authSecretSize)
	}

	point, err := decodeKey(p256dh)
	if err != nil {
		return fmt.Errorf("%w: p256dh is not base64url: %w", ErrInvalidKeys, err)
	}
	if len(point) != p256dhSize || point[0] != 0x04 {
		return fmt.Errorf("%w: p256dh must be a %d byte uncompressed point", ErrInvalidKeys, p256dhSize)
	}
	if _, err := ecdh.P256().NewPublicKey(point); err != nil {
		return fmt.Errorf("%w: p256dh is not a valid P-256 point: %w", ErrInvalidKeys, err)
	}
	return nil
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
