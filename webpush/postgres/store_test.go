package postgres_test

import (
	"context"
	"encoding/base64"
	"log"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ralvarezdev/webpush"
	"github.com/ralvarezdev/webpush/internal/testhelper"
	"github.com/ralvarezdev/webpush/postgres"
)

// encKey base64url-encodes s, standing in for a real Web Push auth/p256dh
// key (which Store expects to receive already base64url-encoded, as browsers
// hand them out).
func encKey(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

// testPool is shared across tests in this package: TestMain starts a single
// Postgres container for the whole run and go test's TestXxx functions have
// no way to receive it other than package state.
//
//nolint:gochecknoglobals // shared testcontainers pool, set once in TestMain
var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()

	c, err := testhelper.StartContainer(ctx)
	if err != nil {
		log.Fatalf("failed to start test postgres container: %v", err)
	}
	testPool = c.Pool()

	code := m.Run()

	if err := c.Close(ctx); err != nil {
		log.Printf("failed to close test postgres container: %v", err)
	}
	os.Exit(code)
}

func TestStoreSave(t *testing.T) {
	t.Parallel()
	pool := testPool
	store := postgres.NewStore(pool)
	ctx := context.Background()

	userID := uuid.New().String()
	endpoint := "https://example.com/push/" + uuid.New().String()

	sub := webpush.Subscription{
		UserID:   userID,
		Endpoint: endpoint,
		Auth:     encKey("auth_key_123"),
		P256dh:   encKey("p256dh_key_456"),
	}

	err := store.Save(ctx, sub)
	if err != nil {
		t.Fatalf("failed to save subscription: %v", err)
	}
}

func TestStoreSaveUpsert(t *testing.T) {
	t.Parallel()
	pool := testPool
	store := postgres.NewStore(pool)
	ctx := context.Background()

	userID := uuid.New().String()
	endpoint := "https://example.com/push/" + uuid.New().String()

	sub := webpush.Subscription{
		UserID:   userID,
		Endpoint: endpoint,
		Auth:     encKey("auth_v1"),
		P256dh:   encKey("p256dh_v1"),
	}

	// Save first time
	err := store.Save(ctx, sub)
	if err != nil {
		t.Fatalf("failed to save subscription: %v", err)
	}

	// Update with same endpoint (upsert)
	sub.Auth = encKey("auth_v2")
	sub.P256dh = encKey("p256dh_v2")
	err = store.Save(ctx, sub)
	if err != nil {
		t.Fatalf("failed to upsert subscription: %v", err)
	}

	// Verify updated keys
	subs, err := store.FindByUserID(ctx, userID)
	if err != nil {
		t.Fatalf("failed to find subscriptions: %v", err)
	}

	if len(subs) != 1 {
		t.Errorf("expected 1 subscription, got %d", len(subs))
	}

	if subs[0].Auth != encKey("auth_v2") || subs[0].P256dh != encKey("p256dh_v2") {
		t.Errorf("expected updated keys, got Auth=%s P256dh=%s", subs[0].Auth, subs[0].P256dh)
	}
}

func TestStoreFindByUserID(t *testing.T) {
	t.Parallel()
	pool := testPool
	store := postgres.NewStore(pool)
	ctx := context.Background()

	userID := uuid.New().String()

	// Create multiple subscriptions for the same user
	for range 3 {
		endpoint := "https://example.com/push/" + uuid.New().String()
		sub := webpush.Subscription{
			UserID:   userID,
			Endpoint: endpoint,
			Auth:     encKey("auth_" + uuid.New().String()[:8]),
			P256dh:   encKey("p256dh_" + uuid.New().String()[:8]),
		}
		if err := store.Save(ctx, sub); err != nil {
			t.Fatalf("failed to save subscription: %v", err)
		}
	}

	subs, err := store.FindByUserID(ctx, userID)
	if err != nil {
		t.Fatalf("failed to find subscriptions: %v", err)
	}

	if len(subs) != 3 {
		t.Errorf("expected 3 subscriptions, got %d", len(subs))
	}

	// Verify all have correct userID
	for _, sub := range subs {
		if sub.UserID != userID {
			t.Errorf("expected userID %s, got %s", userID, sub.UserID)
		}
		if sub.Endpoint == "" {
			t.Error("expected non-empty endpoint")
		}
		if sub.Auth == "" || sub.P256dh == "" {
			t.Error("expected non-empty auth and p256dh")
		}
		if sub.CreatedAt.IsZero() {
			t.Error("expected non-zero created_at")
		}
	}
}

func TestStoreFindByUserIDEmpty(t *testing.T) {
	t.Parallel()
	pool := testPool
	store := postgres.NewStore(pool)
	ctx := context.Background()

	userID := uuid.New().String()

	subs, err := store.FindByUserID(ctx, userID)
	if err != nil {
		t.Fatalf("failed to find subscriptions: %v", err)
	}

	if len(subs) != 0 {
		t.Errorf("expected 0 subscriptions, got %d", len(subs))
	}
}

func TestStoreDeleteByEndpoint(t *testing.T) {
	t.Parallel()
	pool := testPool
	store := postgres.NewStore(pool)
	ctx := context.Background()

	userID := uuid.New().String()
	endpoint := "https://example.com/push/" + uuid.New().String()

	// Save subscription
	sub := webpush.Subscription{
		UserID:   userID,
		Endpoint: endpoint,
		Auth:     encKey("auth_123"),
		P256dh:   encKey("p256dh_456"),
	}
	if err := store.Save(ctx, sub); err != nil {
		t.Fatalf("failed to save subscription: %v", err)
	}

	// Verify it exists
	subs, err := store.FindByUserID(ctx, userID)
	if err != nil {
		t.Fatalf("failed to find subscriptions: %v", err)
	}
	if len(subs) != 1 {
		t.Fatalf("expected 1 subscription, got %d", len(subs))
	}

	// Delete it
	err = store.DeleteByEndpoint(ctx, endpoint)
	if err != nil {
		t.Fatalf("failed to delete subscription: %v", err)
	}

	// Verify it's gone
	subs, err = store.FindByUserID(ctx, userID)
	if err != nil {
		t.Fatalf("failed to find subscriptions: %v", err)
	}
	if len(subs) != 0 {
		t.Errorf("expected 0 subscriptions after delete, got %d", len(subs))
	}
}

func TestStoreSubscriptionTimestamp(t *testing.T) {
	t.Parallel()
	pool := testPool
	store := postgres.NewStore(pool)
	ctx := context.Background()

	userID := uuid.New().String()
	endpoint := "https://example.com/push/" + uuid.New().String()

	sub := webpush.Subscription{
		UserID:   userID,
		Endpoint: endpoint,
		Auth:     encKey("auth_123"),
		P256dh:   encKey("p256dh_456"),
	}

	beforeSave := time.Now()
	err := store.Save(ctx, sub)
	afterSave := time.Now()
	if err != nil {
		t.Fatalf("failed to save subscription: %v", err)
	}

	subs, err := store.FindByUserID(ctx, userID)
	if err != nil {
		t.Fatalf("failed to find subscriptions: %v", err)
	}

	if len(subs) != 1 {
		t.Fatalf("expected 1 subscription, got %d", len(subs))
	}

	// Verify created_at is within expected range
	if subs[0].CreatedAt.Before(beforeSave) || subs[0].CreatedAt.After(afterSave.Add(1*time.Second)) {
		t.Errorf("expected created_at between %v and %v, got %v",
			beforeSave, afterSave.Add(1*time.Second), subs[0].CreatedAt)
	}
}
