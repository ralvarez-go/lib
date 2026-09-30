package vapid

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	webpushgo "github.com/SherClockHolmes/webpush-go"

	"github.com/ralvarezdev/webpush"
)

// pushSubscription returns a subscription pointing at endpoint, with the
// browser-side keys webpush-go needs to encrypt a payload.
func pushSubscription(t *testing.T, endpoint string) webpush.Subscription {
	t.Helper()

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate p256dh key: %v", err)
	}
	auth := make([]byte, 16)
	if _, err := rand.Read(auth); err != nil {
		t.Fatalf("generate auth secret: %v", err)
	}

	return webpush.Subscription{
		Endpoint: endpoint,
		P256dh:   base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(auth),
	}
}

func newTestSender(t *testing.T) *Sender {
	t.Helper()

	private, public, err := webpushgo.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("generate VAPID keys: %v", err)
	}

	return New(Config{
		PublicKey:  public,
		PrivateKey: private,
		Subscriber: "mailto:ops@example.com",
		TTL:        defaultTTL,
	})
}

func TestSend_PushServiceStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		body     string
		wantIn   string
		status   int
		wantErr  bool
		wantGone bool
	}{
		{name: "created", status: http.StatusCreated},
		{name: "ok", status: http.StatusOK},
		{name: "not found is gone", status: http.StatusNotFound, wantErr: true, wantGone: true},
		{name: "gone", status: http.StatusGone, wantErr: true, wantGone: true},
		{
			name:    "bad request",
			status:  http.StatusBadRequest,
			body:    "invalid payload",
			wantErr: true,
			wantIn:  "400: invalid payload",
		},
		{name: "vapid rejected", status: http.StatusForbidden, body: "bad jwt", wantErr: true, wantIn: "403: bad jwt"},
		{name: "payload too large", status: http.StatusRequestEntityTooLarge, wantErr: true, wantIn: "413"},
		{name: "throttled", status: http.StatusTooManyRequests, wantErr: true, wantIn: "429"},
		{name: "push service down", status: http.StatusServiceUnavailable, wantErr: true, wantIn: "503"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)

			err := newTestSender(t).Send(
				t.Context(),
				pushSubscription(t, srv.URL),
				webpush.Notification{Title: "t", Body: "b"},
			)

			if !tc.wantErr {
				if err != nil {
					t.Fatalf("Send() = %v, want nil for %d", err, tc.status)
				}

				return
			}
			if err == nil {
				t.Fatalf("Send() = nil, want an error for %d: the push service rejected it", tc.status)
			}
			if got := errors.Is(err, webpush.ErrSubscriptionGone); got != tc.wantGone {
				t.Errorf("errors.Is(err, ErrSubscriptionGone) = %v, want %v (err: %v)", got, tc.wantGone, err)
			}
			if tc.wantIn != "" && !strings.Contains(err.Error(), tc.wantIn) {
				t.Errorf("err = %q, want it to contain %q", err, tc.wantIn)
			}
		})
	}
}

func TestSend_ErrorBodyIsCapped(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(strings.Repeat("x", 10*maxErrorBody)))
	}))
	t.Cleanup(srv.Close)

	err := newTestSender(t).Send(t.Context(), pushSubscription(t, srv.URL), webpush.Notification{Title: "t"})
	if err == nil {
		t.Fatal("Send() = nil, want an error")
	}
	if got := strings.Count(err.Error(), "x"); got != maxErrorBody {
		t.Errorf("error carries %d body bytes, want the cap of %d", got, maxErrorBody)
	}
}
