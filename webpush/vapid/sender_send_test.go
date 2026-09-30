package vapid

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

// newTestSender returns a Sender that may reach srv (loopback) and trusts its
// certificate; everything else is the default client.
func newTestSender(t *testing.T, srv *httptest.Server) *Sender {
	t.Helper()

	s := newGuardedSender(t, func(c *Config) { c.AllowPrivateNetworks = true })
	s.client.Transport.(*http.Transport).TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig

	return s
}

// newGuardedSender returns a Sender built from the configured Config plus
// fresh VAPID keys.
func newGuardedSender(t *testing.T, configure func(*Config)) *Sender {
	t.Helper()

	var cfg Config
	if configure != nil {
		configure(&cfg)
	}

	private, public, err := webpushgo.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("generate VAPID keys: %v", err)
	}
	cfg.PublicKey, cfg.PrivateKey, cfg.Subscriber = public, private, "mailto:ops@example.com"

	return New(cfg)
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

			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)

			err := newTestSender(t, srv).Send(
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

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(strings.Repeat("x", 10*maxErrorBody)))
	}))
	t.Cleanup(srv.Close)

	err := newTestSender(t, srv).Send(t.Context(), pushSubscription(t, srv.URL), webpush.Notification{Title: "t"})
	if err == nil {
		t.Fatal("Send() = nil, want an error")
	}
	if got := strings.Count(err.Error(), "x"); got != maxErrorBody {
		t.Errorf("error carries %d body bytes, want the cap of %d", got, maxErrorBody)
	}
}

func TestSend_ErrorsAreSendErrors(t *testing.T) {
	t.Parallel()

	retryAt := time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)
	tests := []struct {
		name          string
		retryAfter    string
		status        int
		wantPermanent bool
		wantRetry     bool
		exactRetry    time.Duration
	}{
		{name: "429 seconds", status: 429, retryAfter: "120", wantRetry: true, exactRetry: 120 * time.Second},
		{name: "503 http-date", status: 503, retryAfter: retryAt, wantRetry: true},
		{name: "503 garbage", status: 503, retryAfter: "soon"},
		{name: "500 ignores header", status: 500, retryAfter: "5"},
		{name: "400", status: 400, wantPermanent: true},
		{name: "401", status: 401, wantPermanent: true},
		{name: "403", status: 403, wantPermanent: true},
		{name: "413", status: 413, wantPermanent: true},
		{name: "410", status: 410, wantPermanent: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.WriteHeader(tc.status)
			}))
			t.Cleanup(srv.Close)

			err := newTestSender(t, srv).Send(
				t.Context(), pushSubscription(t, srv.URL), webpush.Notification{Title: "t"},
			)
			var se *webpush.SendError
			if !errors.As(err, &se) {
				t.Fatalf("Send() = %v, want a *webpush.SendError", err)
			}
			if se.StatusCode != tc.status {
				t.Errorf("StatusCode = %d, want %d", se.StatusCode, tc.status)
			}
			if se.Permanent() != tc.wantPermanent {
				t.Errorf("Permanent() = %v, want %v", se.Permanent(), tc.wantPermanent)
			}
			switch {
			case tc.exactRetry != 0 && se.RetryAfter != tc.exactRetry:
				t.Errorf("RetryAfter = %v, want %v", se.RetryAfter, tc.exactRetry)
			case tc.wantRetry && (se.RetryAfter <= 0 || se.RetryAfter > time.Hour):
				t.Errorf("RetryAfter = %v, want within (0, 1h]", se.RetryAfter)
			case !tc.wantRetry && se.RetryAfter != 0:
				t.Errorf("RetryAfter = %v, want 0", se.RetryAfter)
			}
		})
	}
}

func TestSend_NetworkErrorIsTemporary(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	sub := pushSubscription(t, srv.URL)
	sender := newTestSender(t, srv)
	srv.Close()

	err := sender.Send(t.Context(), sub, webpush.Notification{Title: "t"})
	var se *webpush.SendError
	if !errors.As(err, &se) || !se.Temporary() || se.StatusCode != 0 {
		t.Errorf("Send() = %v, want a temporary SendError without a status", err)
	}
}

func TestParseRetryAfter(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		in   string
		want time.Duration
	}{
		{"", 0},
		{"30", 30 * time.Second},
		{" 30 ", 30 * time.Second},
		{"-5", 0},
		{"abc", 0},
		{now.Add(90 * time.Second).Format(http.TimeFormat), 90 * time.Second},
		{now.Add(-time.Hour).Format(http.TimeFormat), 0},
	}
	for _, tc := range tests {
		if got := parseRetryAfter(tc.in, now); got != tc.want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestSend_PayloadTooLarge(t *testing.T) {
	t.Parallel()

	var hit atomic.Bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit.Store(true) }))
	t.Cleanup(srv.Close)

	sender := newTestSender(t, srv)
	sub := pushSubscription(t, srv.URL)

	err := sender.Send(t.Context(), sub, webpush.Notification{Body: strings.Repeat("x", webpush.MaxPayloadSize)})
	if !errors.Is(err, webpush.ErrPayloadTooLarge) {
		t.Fatalf("Send() = %v, want ErrPayloadTooLarge", err)
	}
	if hit.Load() {
		t.Error("an oversized payload reached the push service")
	}

	// The largest allowed payload must still go through: pad the body so the
	// JSON is exactly MaxPayloadSize bytes.
	n := webpush.Notification{Body: ""}
	base, err := json.Marshal(n)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	n.Body = strings.Repeat("x", webpush.MaxPayloadSize-len(base))
	if err = sender.Send(t.Context(), sub, n); err != nil {
		t.Errorf("Send() at exactly MaxPayloadSize = %v, want nil", err)
	}
}

func TestSend_RefusesNonPublicAddresses(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("request reached a loopback server despite the guard")
	}))
	t.Cleanup(srv.Close)

	// Default config: the loopback test server must be refused at dial time.
	sender := newGuardedSender(t, nil)
	err := sender.Send(t.Context(), pushSubscription(t, srv.URL), webpush.Notification{Title: "t"})
	if !errors.Is(err, webpush.ErrEndpointForbidden) {
		t.Fatalf("Send() = %v, want ErrEndpointForbidden", err)
	}
	var se *webpush.SendError
	if !errors.As(err, &se) || !se.Permanent() {
		t.Errorf("want a permanent SendError, got %v", err)
	}
}

func TestSend_RefusesRedirects(t *testing.T) {
	t.Parallel()

	target := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("redirect was followed")
	}))
	t.Cleanup(target.Close)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)

	err := newTestSender(t, srv).Send(t.Context(), pushSubscription(t, srv.URL), webpush.Notification{Title: "t"})
	var se *webpush.SendError
	if !errors.As(err, &se) || se.StatusCode != http.StatusTemporaryRedirect || !se.Permanent() {
		t.Errorf("Send() = %v, want a permanent SendError carrying 307", err)
	}
}

func TestSend_AllowedHosts(t *testing.T) {
	t.Parallel()

	sender := newGuardedSender(t, func(c *Config) { c.AllowedHosts = []string{"push.example.com"} })
	err := sender.Send(t.Context(), pushSubscription(t, "https://evil.example.net/x"), webpush.Notification{Title: "t"})
	if !errors.Is(err, webpush.ErrEndpointNotAllowed) {
		t.Errorf("Send() = %v, want ErrEndpointNotAllowed", err)
	}
}

func TestHostAllowed(t *testing.T) {
	t.Parallel()

	allowed := []string{"fcm.googleapis.com", ".Push.Apple.com."}
	tests := []struct {
		host string
		want bool
	}{
		{"fcm.googleapis.com", true},
		{"FCM.googleapis.com", true},
		{"a.fcm.googleapis.com", true},
		{"web.push.apple.com", true},
		{"evilfcm.googleapis.com", false},
		{"fcm.googleapis.com.evil.net", false},
		{"googleapis.com", false},
		{"", false},
	}
	for _, tc := range tests {
		if got := hostAllowed(tc.host, allowed); got != tc.want {
			t.Errorf("hostAllowed(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
	if hostAllowed("x.com", []string{""}) {
		t.Error("an empty allowlist entry must match nothing")
	}
}

func TestSend_HTTPClientOverride(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)

	// The override is used as-is, so the loopback server is reachable without
	// AllowPrivateNetworks.
	sender := newGuardedSender(t, func(c *Config) { c.HTTPClient = srv.Client() })
	if err := sender.Send(t.Context(), pushSubscription(t, srv.URL), webpush.Notification{Title: "t"}); err != nil {
		t.Errorf("Send() = %v, want nil", err)
	}
}

func TestSend_DefaultTimeout(t *testing.T) {
	t.Parallel()

	if got := newGuardedSender(t, nil).client.Timeout; got != defaultTimeout {
		t.Errorf("default client timeout = %v, want %v", got, defaultTimeout)
	}

	release := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(func() { close(release); srv.Close() })

	sender := newTestSender(t, srv)
	sender.client.Timeout = 50 * time.Millisecond
	err := sender.Send(t.Context(), pushSubscription(t, srv.URL), webpush.Notification{Title: "t"})
	var se *webpush.SendError
	if !errors.As(err, &se) || !se.Temporary() {
		t.Errorf("Send() = %v, want a temporary SendError on timeout", err)
	}
}

func TestSend_RejectsHTTPEndpoint(t *testing.T) {
	t.Parallel()

	err := newGuardedSender(t, nil).Send(
		t.Context(), pushSubscription(t, "http://example.com/x"), webpush.Notification{},
	)
	if !errors.Is(err, webpush.ErrInvalidEndpoint) {
		t.Errorf("Send() = %v, want ErrInvalidEndpoint", err)
	}
}

func TestPublicKeyAndGenerateKeys(t *testing.T) {
	t.Parallel()

	keys, err := GenerateKeys()
	if err != nil || keys.Public == "" || keys.Private == "" {
		t.Fatalf("GenerateKeys() = %+v, %v", keys, err)
	}
	if got := New(Config{
		HTTPClient: nil, PublicKey: keys.Public, PrivateKey: keys.Private, Subscriber: "", AllowedHosts: nil,
		TTL: 0, Timeout: 0, AllowPrivateNetworks: false,
	}).PublicKey(); got != keys.Public {
		t.Errorf("PublicKey() = %q, want %q", got, keys.Public)
	}
}

func TestForbiddenIP(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		"127.0.0.1":            true,
		"::1":                  true,
		"10.1.2.3":             true,
		"172.16.0.1":           true,
		"192.168.1.1":          true,
		"169.254.169.254":      true,
		"fe80::1":              true,
		"fc00::1":              true,
		"0.0.0.0":              true,
		"::":                   true,
		"100.64.0.1":           true,
		"224.0.0.1":            true,
		"::ffff:127.0.0.1":     true,
		"::ffff:10.0.0.1":      true,
		"8.8.8.8":              false,
		"172.32.0.1":           false,
		"2607:f8b0:4004::200e": false,
		"::ffff:8.8.8.8":       false,
	}
	for addr, want := range tests {
		if got := forbiddenIP(netip.MustParseAddr(addr)); got != want {
			t.Errorf("forbiddenIP(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestGuardAddress(t *testing.T) {
	t.Parallel()

	if err := guardAddress("tcp", "127.0.0.1:443", nil); !errors.Is(err, webpush.ErrEndpointForbidden) {
		t.Errorf("guardAddress(loopback) = %v, want ErrEndpointForbidden", err)
	}
	if err := guardAddress("tcp", "[fe80::1%eth0]:443", nil); !errors.Is(err, webpush.ErrEndpointForbidden) {
		t.Errorf("guardAddress(zoned link-local) = %v, want ErrEndpointForbidden", err)
	}
	if err := guardAddress("tcp", "8.8.8.8:443", nil); err != nil {
		t.Errorf("guardAddress(public) = %v, want nil", err)
	}
	if err := guardAddress("tcp", "not-an-address", nil); !errors.Is(err, webpush.ErrEndpointForbidden) {
		t.Errorf("guardAddress(garbage) = %v, want ErrEndpointForbidden", err)
	}
}
