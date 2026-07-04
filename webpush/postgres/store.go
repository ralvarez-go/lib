// Package postgres implements webpush.SubscriptionStore using pgx.
//
// Expects a table matching:
//
//	CREATE TABLE push_subscriptions (
//	    id         uuid        PRIMARY KEY,
//	    user_id    uuid        NOT NULL,
//	    endpoint   text        NOT NULL UNIQUE,
//	    auth       text        NOT NULL,
//	    p256dh     text        NOT NULL,
//	    created_at timestamptz NOT NULL DEFAULT now()
//	);
//	CREATE INDEX push_subscriptions_user_idx ON push_subscriptions (user_id);
package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ralvarezdev/webpush"
)

// Store implements webpush.SubscriptionStore backed by PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore constructs a Store.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Save implements webpush.SubscriptionStore. Assigns a fresh UUID v7 on
// first insert; on an existing endpoint it updates the keys in place and
// leaves the stored id untouched.
func (s *Store) Save(ctx context.Context, sub webpush.Subscription) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("postgres: generate subscription id: %w", err)
	}

	const q = `
		INSERT INTO push_subscriptions (id, user_id, endpoint, auth, p256dh)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (endpoint) DO UPDATE SET auth = EXCLUDED.auth, p256dh = EXCLUDED.p256dh`
	if _, err := s.pool.Exec(ctx, q, id.String(), sub.UserID, sub.Endpoint, sub.Auth, sub.P256dh); err != nil {
		return fmt.Errorf("postgres: save subscription: %w", err)
	}
	return nil
}

// FindByUserID implements webpush.SubscriptionStore.
func (s *Store) FindByUserID(ctx context.Context, userID string) ([]webpush.Subscription, error) {
	const q = `
		SELECT id, user_id, endpoint, auth, p256dh, created_at
		  FROM push_subscriptions
		 WHERE user_id = $1
		 ORDER BY created_at`
	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("postgres: find subscriptions: %w", err)
	}
	defer rows.Close()

	var subs []webpush.Subscription
	for rows.Next() {
		var sub webpush.Subscription
		if err := rows.Scan(&sub.ID, &sub.UserID, &sub.Endpoint, &sub.Auth, &sub.P256dh, &sub.CreatedAt); err != nil {
			return nil, fmt.Errorf("postgres: scan subscription: %w", err)
		}
		subs = append(subs, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: find subscriptions: %w", err)
	}
	return subs, nil
}

// DeleteByEndpoint implements webpush.SubscriptionStore.
func (s *Store) DeleteByEndpoint(ctx context.Context, endpoint string) error {
	const q = `DELETE FROM push_subscriptions WHERE endpoint = $1`
	if _, err := s.pool.Exec(ctx, q, endpoint); err != nil {
		return fmt.Errorf("postgres: delete subscription: %w", err)
	}
	return nil
}
