package vapid

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ralvarezdev/webpush"
)

func TestSend_ErrorBodyIsQuoted(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("oops\nlevel=ERROR msg=\"forged\"\r\x1b[31m"))
	}))
	t.Cleanup(srv.Close)

	err := newTestSender(t, srv).Send(t.Context(), pushSubscription(t, srv.URL), webpush.Notification{Title: "t"})
	if err == nil {
		t.Fatal("Send() = nil, want error")
	}
	for _, bad := range []string{"\n", "\r", "\x1b"} {
		if strings.Contains(err.Error(), bad) {
			t.Errorf("error %q contains raw control char %q", err, bad)
		}
	}
}

func TestSend_RetryAfterIsCapped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		max  time.Duration
		want time.Duration
	}{
		{"default 24h", 0, 24 * time.Hour},
		{"configured", time.Minute, time.Minute},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "4294967295")
				w.WriteHeader(http.StatusTooManyRequests)
			}))
			t.Cleanup(srv.Close)

			s := newTestSender(t, srv)
			s.cfg.MaxRetryAfter = tc.max
			if tc.max == 0 {
				s.cfg.MaxRetryAfter = defaultMaxRetryAfter
			}
			err := s.Send(t.Context(), pushSubscription(t, srv.URL), webpush.Notification{Title: "t"})
			var se *webpush.SendError
			if !errors.As(err, &se) || se.RetryAfter != tc.want {
				t.Errorf("RetryAfter = %v (err %v), want %v", se, err, tc.want)
			}
		})
	}
}

func TestNew_DefaultsMaxRetryAfter(t *testing.T) {
	t.Parallel()

	var cfg Config
	if got := New(cfg).cfg.MaxRetryAfter; got != 24*time.Hour {
		t.Errorf("MaxRetryAfter = %v, want 24h", got)
	}
}

func TestSend_InvalidKeysArePermanent(t *testing.T) {
	t.Parallel()

	sub := pushSubscription(t, "https://example.com/push")
	sub.P256dh = sub.Auth // wrong size: rejected before the network
	err := newGuardedSender(t, nil).Send(t.Context(), sub, webpush.Notification{Title: "t"})

	var se *webpush.SendError
	if !errors.As(err, &se) || !se.Permanent() || !errors.Is(err, webpush.ErrInvalidKeys) {
		t.Errorf("Send() = %v, want permanent ErrInvalidKeys", err)
	}
}

func TestIsKeyError(t *testing.T) {
	t.Parallel()

	for _, msg := range []string{
		"Unmarshal Error: Public key is not a valid point on the curve",
		"Encryption error: ECDH shared secret isn't on curve",
	} {
		if !isKeyError(errors.New(msg)) {
			t.Errorf("isKeyError(%q) = false", msg)
		}
	}
	if isKeyError(errors.New("connection refused")) {
		t.Error("isKeyError(connection refused) = true")
	}
}
