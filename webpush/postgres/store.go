// Package postgres implements webpush.SubscriptionStore backed by
// PostgreSQL. SQL is executed via sqlc-generated code in the db/
// subdirectory; migrations/ is the source of truth for codegen — apply
// those via the migrate package (or whatever migration system the
// consuming app already uses).
package postgres

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ralvarezdev/webpush"
	db "github.com/ralvarezdev/webpush/postgres/db"
)

// decodeKey decodes a base64url-encoded Web Push key (auth or p256dh) as
// returned by PushSubscription.toJSON() on the client, tolerating both
// padded and unpadded input.
func decodeKey(s string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return nil, fmt.Errorf("postgres: decode base64url key: %w", err)
	}
	return b, nil
}

// Compile-time checks that Store provides the ports and optional capabilities.
var (
	_ webpush.SubscriptionStore   = (*Store)(nil)
	_ webpush.UserEndpointDeleter = (*Store)(nil)
	_ webpush.UserDeleter         = (*Store)(nil)
)

// Store implements webpush.SubscriptionStore backed by PostgreSQL, plus the
// optional webpush.UserEndpointDeleter and webpush.UserDeleter.
type Store struct {
	q *db.Queries
}

// NewStore constructs a Store.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{q: db.New(pool)}
}

// Save implements webpush.SubscriptionStore. Assigns a fresh UUID v7 on
// first insert.
//
// The endpoint identifies a browser registration, so it is unique across all
// users: saving an endpoint that already exists (ON CONFLICT (endpoint))
// transfers it to sub.UserID — the newest login owns it, so a shared browser
// notifies whoever signed in last, never the previous user. The keys,
// UserAgent and ExpiresAt are replaced by sub's (unset values clear the
// stored ones); the stored id and created_at are kept.
func (s *Store) Save(ctx context.Context, sub webpush.Subscription) error {
	if err := sub.Validate(); err != nil {
		return fmt.Errorf("postgres: %w", err)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("postgres: generate subscription id: %w", err)
	}

	auth, err := decodeKey(sub.Auth)
	if err != nil {
		return fmt.Errorf("postgres: decode auth key: %w", err)
	}
	p256dh, err := decodeKey(sub.P256dh)
	if err != nil {
		return fmt.Errorf("postgres: decode p256dh key: %w", err)
	}

	if err := s.q.SaveSubscription(ctx, db.SaveSubscriptionParams{
		ID:        id.String(),
		UserID:    sub.UserID,
		Endpoint:  sub.Endpoint,
		Auth:      auth,
		P256dh:    p256dh,
		UserAgent: pgtype.Text{String: sub.UserAgent, Valid: sub.UserAgent != ""},
		ExpiresAt: pgtype.Timestamptz{Time: sub.ExpiresAt, Valid: !sub.ExpiresAt.IsZero()},
	}); err != nil {
		return fmt.Errorf("postgres: save subscription: %w", err)
	}
	return nil
}

// FindByUserID implements webpush.SubscriptionStore.
func (s *Store) FindByUserID(ctx context.Context, userID string) ([]webpush.Subscription, error) {
	rows, err := s.q.FindSubscriptionsByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("postgres: find subscriptions: %w", err)
	}
	subs := make([]webpush.Subscription, len(rows))
	for i, r := range rows {
		subs[i] = webpush.Subscription{
			ID:        r.ID,
			UserID:    r.UserID,
			Endpoint:  r.Endpoint,
			Auth:      base64.RawURLEncoding.EncodeToString(r.Auth),
			P256dh:    base64.RawURLEncoding.EncodeToString(r.P256dh),
			CreatedAt: r.CreatedAt.Time,
			UserAgent: r.UserAgent.String,
			ExpiresAt: r.ExpiresAt.Time,
		}
	}
	return subs, nil
}

// DeleteByEndpoint implements webpush.SubscriptionStore.
func (s *Store) DeleteByEndpoint(ctx context.Context, endpoint string) error {
	if err := s.q.DeleteSubscriptionByEndpoint(ctx, endpoint); err != nil {
		return fmt.Errorf("postgres: delete subscription: %w", err)
	}
	return nil
}

// DeleteByUserAndEndpoint implements webpush.UserEndpointDeleter. A subscription
// that is missing, or owned by another user, is left alone and is not an error.
func (s *Store) DeleteByUserAndEndpoint(ctx context.Context, userID, endpoint string) error {
	if err := s.q.DeleteSubscriptionByUserAndEndpoint(ctx, db.DeleteSubscriptionByUserAndEndpointParams{
		UserID:   userID,
		Endpoint: endpoint,
	}); err != nil {
		return fmt.Errorf("postgres: delete user subscription: %w", err)
	}
	return nil
}

// DeleteByUserID implements webpush.UserDeleter.
func (s *Store) DeleteByUserID(ctx context.Context, userID string) error {
	if err := s.q.DeleteSubscriptionsByUserID(ctx, userID); err != nil {
		return fmt.Errorf("postgres: delete user subscriptions: %w", err)
	}
	return nil
}
