package webpush_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ralvarezdev/webpush"
)

type fakeStore struct {
	findErr error
	deleted []string
	subs    []webpush.Subscription
	mu      sync.Mutex
}

func (f *fakeStore) Save(context.Context, webpush.Subscription) error { return nil }

func (f *fakeStore) FindByUserID(context.Context, string) ([]webpush.Subscription, error) {
	return f.subs, f.findErr
}

func (f *fakeStore) DeleteByEndpoint(_ context.Context, endpoint string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, "endpoint:"+endpoint)
	return nil
}

// scopedStore also implements the optional UserEndpointDeleter.
type scopedStore struct{ fakeStore }

func (f *scopedStore) DeleteByUserAndEndpoint(_ context.Context, userID, endpoint string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, userID+":"+endpoint)
	return nil
}

// staleStore also implements StaleDeleter; it records the owner, endpoint and
// keys it was asked to match as "stale:user:endpoint:auth:p256dh".
type staleStore struct {
	scopedStore
}

func (f *staleStore) DeleteStale(_ context.Context, sub webpush.Subscription) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, "stale:"+sub.UserID+":"+sub.Endpoint+":"+sub.Auth+":"+sub.P256dh)
	return nil
}

type funcSender func(webpush.Subscription) error

func (f funcSender) Send(_ context.Context, sub webpush.Subscription, _ webpush.Notification) error {
	return f(sub)
}

func subsN(n int) []webpush.Subscription {
	subs := make([]webpush.Subscription, n)
	for i := range subs {
		subs[i] = webpush.Subscription{Endpoint: fmt.Sprintf("https://example.com/%d", i)}
	}
	return subs
}

func TestNotifyOutcomesAndPrune(t *testing.T) {
	t.Parallel()

	store := &fakeStore{subs: subsN(3)}
	sender := funcSender(func(sub webpush.Subscription) error {
		switch sub.Endpoint {
		case "https://example.com/1":
			return &webpush.SendError{StatusCode: 410, Err: webpush.ErrSubscriptionGone}
		case "https://example.com/2":
			return &webpush.SendError{StatusCode: 503, Err: errors.New("down")}
		}
		return nil
	})

	res, err := webpush.Notify(t.Context(), store, sender, "u1", webpush.Notification{Title: "t"})
	if err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if res.Sent() != 1 || res.Pruned() != 1 || res.Failed() != 1 {
		t.Errorf("sent/pruned/failed = %d/%d/%d, want 1/1/1", res.Sent(), res.Pruned(), res.Failed())
	}
	for i, o := range res.Outcomes {
		if o.Subscription.Endpoint != store.subs[i].Endpoint {
			t.Errorf("outcome %d out of order: %s", i, o.Subscription.Endpoint)
		}
	}
	if len(store.deleted) != 1 || store.deleted[0] != "endpoint:https://example.com/1" {
		t.Errorf("deleted = %v, want only the gone endpoint via DeleteByEndpoint", store.deleted)
	}
}

func TestNotifyPrunesScopedToUserWhenSupported(t *testing.T) {
	t.Parallel()

	store := &scopedStore{fakeStore{subs: subsN(1)}}
	sender := funcSender(func(webpush.Subscription) error { return webpush.ErrSubscriptionGone })

	if _, err := webpush.Notify(t.Context(), store, sender, "u1", webpush.Notification{}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "u1:https://example.com/0" {
		t.Errorf("deleted = %v, want the user-scoped delete", store.deleted)
	}
}

func TestNotifyLoadError(t *testing.T) {
	t.Parallel()

	boom := errors.New("db down")
	_, err := webpush.Notify(t.Context(), &fakeStore{findErr: boom}, funcSender(nil), "u", webpush.Notification{})
	if !errors.Is(err, boom) {
		t.Errorf("Notify = %v, want it to wrap the load error", err)
	}
}

func TestNotifyBoundsConcurrency(t *testing.T) {
	t.Parallel()

	const limit = 3
	var inFlight, peak atomic.Int32
	release := make(chan struct{})
	sender := funcSender(func(webpush.Subscription) error {
		cur := inFlight.Add(1)
		for {
			p := peak.Load()
			if cur <= p || peak.CompareAndSwap(p, cur) {
				break
			}
		}
		<-release
		inFlight.Add(-1)
		return nil
	})

	done := make(chan webpush.Result)
	go func() {
		res, _ := webpush.NotifyConfig{Concurrency: limit}.Notify(
			t.Context(), &fakeStore{subs: subsN(10)}, sender, "u", webpush.Notification{},
		)
		done <- res
	}()

	// Let sends pile up against the limit before releasing them.
	for inFlight.Load() < limit {
		_ = inFlight.Load()
	}
	close(release)
	res := <-done

	if res.Sent() != 10 {
		t.Errorf("Sent() = %d, want 10", res.Sent())
	}
	if peak.Load() > limit {
		t.Errorf("peak concurrency = %d, want <= %d", peak.Load(), limit)
	}
}

func TestNotifyCanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	res, err := webpush.NotifyConfig{Concurrency: 1}.Notify(
		ctx, &fakeStore{subs: subsN(2)},
		funcSender(func(webpush.Subscription) error { return ctx.Err() }), "u", webpush.Notification{},
	)
	if err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if res.Sent() != 0 {
		t.Errorf("Sent() = %d, want 0", res.Sent())
	}
}

func TestNotifyPrefersConditionalDelete(t *testing.T) {
	t.Parallel()

	store := &staleStore{scopedStore{fakeStore{subs: subsN(1)}}}
	store.subs[0].Auth, store.subs[0].P256dh = "a", "p"
	sender := funcSender(func(webpush.Subscription) error { return webpush.ErrSubscriptionGone })

	if _, err := webpush.Notify(t.Context(), store, sender, "u1", webpush.Notification{}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	want := "stale:u1:https://example.com/0:a:p"
	if len(store.deleted) != 1 || store.deleted[0] != want {
		t.Errorf("deleted = %v, want only [%s] via DeleteStale", store.deleted, want)
	}
}

func TestNotifyPrunesJunkKeySubscription(t *testing.T) {
	t.Parallel()

	store := &fakeStore{subs: []webpush.Subscription{
		{Endpoint: "https://example.com/junk", Auth: "auth", P256dh: "p256dh"},
	}}
	sender := funcSender(func(sub webpush.Subscription) error {
		if err := sub.Validate(); err != nil {
			return &webpush.SendError{Err: err}
		}
		return nil
	})

	res, err := webpush.Notify(t.Context(), store, sender, "u1", webpush.Notification{})
	if err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if res.Pruned() != 1 || res.Failed() != 0 || len(store.deleted) != 1 {
		t.Errorf("pruned/failed/deleted = %d/%d/%v, want 1/0/1 delete", res.Pruned(), res.Failed(), store.deleted)
	}
}
