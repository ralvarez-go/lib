// Package postgres implements webpush.SubscriptionStore backed by
// PostgreSQL. SQL is executed via sqlc-generated code in the db/
// subdirectory; schema.sql at the module root is the source of truth for
// codegen — apply that DDL via whatever migration system the consuming app
// already uses.
package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ralvarezdev/webpush"
	db "github.com/ralvarezdev/webpush/postgres/db"
)

// Store implements webpush.SubscriptionStore backed by PostgreSQL.
type Store struct {
	q *db.Queries
}

// NewStore constructs a Store.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{q: db.New(pool)}
}

// Save implements webpush.SubscriptionStore. Assigns a fresh UUID v7 on
// first insert; on an existing endpoint it updates the keys in place and
// leaves the stored id untouched.
func (s *Store) Save(ctx context.Context, sub webpush.Subscription) error {
	if err := sub.Validate(); err != nil {
		return fmt.Errorf("postgres: %w", err)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("postgres: generate subscription id: %w", err)
	}

	if err := s.q.SaveSubscription(ctx, db.SaveSubscriptionParams{
		ID:       id.String(),
		UserID:   sub.UserID,
		Endpoint: sub.Endpoint,
		Auth:     sub.Auth,
		P256dh:   sub.P256dh,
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
			Auth:      r.Auth,
			P256dh:    r.P256dh,
			CreatedAt: r.CreatedAt.Time,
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
