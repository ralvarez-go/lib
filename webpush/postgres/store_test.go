package postgres_test

import (
	"context"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"flag"
	"log"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"go.ralva.dev/lib/webpush"
	"go.ralva.dev/lib/webpush/internal/testcontainer"
	"go.ralva.dev/lib/webpush/postgres"
)

// authKey derives a valid 16 byte auth secret (base64url) from seed.
func authKey(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}

// pubKey derives a valid uncompressed P-256 public key (base64url) from seed.
func pubKey(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	priv, err := ecdh.P256().NewPrivateKey(sum[:])
	if err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes())
}

// testPool is shared across tests in this package: TestMain starts a single
// Postgres container for the whole run and go test's TestXxx functions have
// no way to receive it other than package state.
//
//nolint:gochecknoglobals // shared testcontainers pool, set once in TestMain
var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		// Container-backed package: the unit tier (-short) runs without Docker.
		log.Print("skipping: container-backed tests need -short off")
		os.Exit(0)
	}
	ctx := context.Background()

	c, err := testcontainer.StartContainer(ctx)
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
		Auth:     authKey("auth_key_123"),
		P256dh:   pubKey("p256dh_key_456"),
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
		Auth:     authKey("auth_v1"),
		P256dh:   pubKey("p256dh_v1"),
	}

	// Save first time
	err := store.Save(ctx, sub)
	if err != nil {
		t.Fatalf("failed to save subscription: %v", err)
	}

	// Update with same endpoint (upsert)
	sub.Auth = authKey("auth_v2")
	sub.P256dh = pubKey("p256dh_v2")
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

	if subs[0].Auth != authKey("auth_v2") || subs[0].P256dh != pubKey("p256dh_v2") {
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
			Auth:     authKey("auth_" + uuid.New().String()[:8]),
			P256dh:   pubKey("p256dh_" + uuid.New().String()[:8]),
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
		Auth:     authKey("auth_123"),
		P256dh:   pubKey("p256dh_456"),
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
		Auth:     authKey("auth_123"),
		P256dh:   pubKey("p256dh_456"),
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

func TestStoreMetadataRoundTrip(t *testing.T) {
	t.Parallel()
	store := postgres.NewStore(testPool)
	ctx := context.Background()

	userID := uuid.New().String()
	endpoint := "https://example.com/push/" + uuid.New().String()
	expires := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Millisecond)

	sub := webpush.Subscription{
		UserID: userID, Endpoint: endpoint, Auth: authKey("a"), P256dh: pubKey("p"),
		UserAgent: "Mozilla/5.0 test", ExpiresAt: expires,
	}
	if err := store.Save(ctx, sub); err != nil {
		t.Fatalf("Save: %v", err)
	}
	subs, err := store.FindByUserID(ctx, userID)
	if err != nil || len(subs) != 1 {
		t.Fatalf("FindByUserID = %v, %v", subs, err)
	}
	if subs[0].UserAgent != sub.UserAgent {
		t.Errorf("UserAgent = %q, want %q", subs[0].UserAgent, sub.UserAgent)
	}
	if !subs[0].ExpiresAt.Equal(expires) {
		t.Errorf("ExpiresAt = %v, want %v", subs[0].ExpiresAt, expires)
	}

	// Saving again with the metadata unset clears it.
	sub.UserAgent, sub.ExpiresAt = "", time.Time{}
	if err = store.Save(ctx, sub); err != nil {
		t.Fatalf("Save again: %v", err)
	}
	subs, _ = store.FindByUserID(ctx, userID)
	if subs[0].UserAgent != "" || !subs[0].ExpiresAt.IsZero() {
		t.Errorf("metadata not cleared: %+v", subs[0])
	}
}

func TestStoreSaveTransfersEndpointToNewestUser(t *testing.T) {
	t.Parallel()
	store := postgres.NewStore(testPool)
	ctx := context.Background()

	first, second := uuid.New().String(), uuid.New().String()
	endpoint := "https://example.com/push/" + uuid.New().String()
	sub := webpush.Subscription{UserID: first, Endpoint: endpoint, Auth: authKey("a"), P256dh: pubKey("p")}
	if err := store.Save(ctx, sub); err != nil {
		t.Fatalf("Save first: %v", err)
	}
	sub.UserID = second
	if err := store.Save(ctx, sub); err != nil {
		t.Fatalf("Save second: %v", err)
	}

	if got, _ := store.FindByUserID(ctx, first); len(got) != 0 {
		t.Errorf("previous owner still has %d subscriptions, want 0", len(got))
	}
	if got, _ := store.FindByUserID(ctx, second); len(got) != 1 {
		t.Errorf("newest user has %d subscriptions, want 1", len(got))
	}
}

func TestStoreDeleteByUserAndEndpoint(t *testing.T) {
	t.Parallel()
	store := postgres.NewStore(testPool)
	ctx := context.Background()

	owner, other := uuid.New().String(), uuid.New().String()
	endpoint := "https://example.com/push/" + uuid.New().String()
	if err := store.Save(ctx, webpush.Subscription{
		UserID: owner, Endpoint: endpoint, Auth: authKey("a"), P256dh: pubKey("p"),
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Another user's delete must not touch the owner's row.
	if err := store.DeleteByUserAndEndpoint(ctx, other, endpoint); err != nil {
		t.Fatalf("DeleteByUserAndEndpoint(other): %v", err)
	}
	if got, _ := store.FindByUserID(ctx, owner); len(got) != 1 {
		t.Fatalf("owner has %d subscriptions after a foreign delete, want 1", len(got))
	}

	if err := store.DeleteByUserAndEndpoint(ctx, owner, endpoint); err != nil {
		t.Fatalf("DeleteByUserAndEndpoint(owner): %v", err)
	}
	if got, _ := store.FindByUserID(ctx, owner); len(got) != 0 {
		t.Errorf("owner has %d subscriptions after delete, want 0", len(got))
	}
}

func TestStoreDeleteByUserID(t *testing.T) {
	t.Parallel()
	store := postgres.NewStore(testPool)
	ctx := context.Background()

	userID, other := uuid.New().String(), uuid.New().String()
	for _, uid := range []string{userID, userID, other} {
		if err := store.Save(ctx, webpush.Subscription{
			UserID: uid, Endpoint: "https://example.com/push/" + uuid.New().String(),
			Auth: authKey("a"), P256dh: pubKey("p"),
		}); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	if err := store.DeleteByUserID(ctx, userID); err != nil {
		t.Fatalf("DeleteByUserID: %v", err)
	}
	if got, _ := store.FindByUserID(ctx, userID); len(got) != 0 {
		t.Errorf("user has %d subscriptions, want 0", len(got))
	}
	if got, _ := store.FindByUserID(ctx, other); len(got) != 1 {
		t.Errorf("other user has %d subscriptions, want 1", len(got))
	}
}

func TestStoreSaveRejectsNonHTTPSEndpoint(t *testing.T) {
	t.Parallel()
	store := postgres.NewStore(testPool)

	err := store.Save(context.Background(), webpush.Subscription{
		UserID: uuid.New().String(), Endpoint: "http://example.com/push",
		Auth: authKey("a"), P256dh: pubKey("p"),
	})
	if !errors.Is(err, webpush.ErrInvalidEndpoint) {
		t.Errorf("Save = %v, want ErrInvalidEndpoint", err)
	}
}

func TestStoreSaveRejectsInvalidKeys(t *testing.T) {
	t.Parallel()
	store := postgres.NewStore(testPool)

	err := store.Save(context.Background(), webpush.Subscription{
		UserID: uuid.New().String(), Endpoint: "https://example.com/push/" + uuid.New().String(),
		Auth: authKey("a"), P256dh: authKey("not a point"),
	})
	if !errors.Is(err, webpush.ErrInvalidKeys) {
		t.Errorf("Save(junk p256dh) = %v, want ErrInvalidKeys", err)
	}
}

func TestStoreDeleteStaleKeepsResavedSubscription(t *testing.T) {
	t.Parallel()
	store := postgres.NewStore(testPool)
	ctx := context.Background()

	user := uuid.New().String()
	endpoint := "https://example.com/push/" + uuid.New().String()
	old := webpush.Subscription{UserID: user, Endpoint: endpoint, Auth: authKey("old"), P256dh: pubKey("old")}
	if err := store.Save(ctx, old); err != nil {
		t.Fatalf("Save old: %v", err)
	}

	// The user resubscribes with fresh keys after the 410 was observed.
	fresh := old
	fresh.Auth, fresh.P256dh = authKey("new"), pubKey("new")
	if err := store.Save(ctx, fresh); err != nil {
		t.Fatalf("Save fresh: %v", err)
	}

	if err := store.DeleteStale(ctx, old); err != nil {
		t.Fatalf("DeleteStale(old): %v", err)
	}
	if got, _ := store.FindByUserID(ctx, user); len(got) != 1 || got[0].Auth != fresh.Auth {
		t.Fatalf("re-saved subscription lost or altered: %+v", got)
	}

	if err := store.DeleteStale(ctx, fresh); err != nil {
		t.Fatalf("DeleteStale(fresh): %v", err)
	}
	if got, _ := store.FindByUserID(ctx, user); len(got) != 0 {
		t.Errorf("matching DeleteStale left %d rows, want 0", len(got))
	}

	// A different owner with the same keys is left alone too.
	other := fresh
	other.UserID = uuid.New().String()
	if err := store.Save(ctx, other); err != nil {
		t.Fatalf("Save other: %v", err)
	}
	if err := store.DeleteStale(ctx, fresh); err != nil {
		t.Fatalf("DeleteStale(foreign): %v", err)
	}
	if got, _ := store.FindByUserID(ctx, other.UserID); len(got) != 1 {
		t.Errorf("foreign DeleteStale removed the owner's row")
	}
}

func TestStoreOwner(t *testing.T) {
	t.Parallel()
	store := postgres.NewStore(testPool)
	ctx := context.Background()

	endpoint := "https://example.com/push/" + uuid.New().String()
	if _, ok, err := store.Owner(ctx, endpoint); err != nil || ok {
		t.Fatalf("Owner(missing) = ok %v, err %v, want false, nil", ok, err)
	}
	user := uuid.New().String()
	if err := store.Save(ctx, webpush.Subscription{
		UserID: user, Endpoint: endpoint, Auth: authKey("a"), P256dh: pubKey("p"),
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, ok, err := store.Owner(ctx, endpoint); err != nil || !ok || got != user {
		t.Errorf("Owner = %q, %v, %v, want %q, true, nil", got, ok, err, user)
	}
}
