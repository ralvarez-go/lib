package webpush_test

import (
	"encoding/base64"
	"errors"
	"testing"

	"go.ralva.dev/lib/webpush"
)

const (
	// validP256dh is the P-256 base point, a real uncompressed point;
	// validAuth is a 16 byte secret.
	validP256dh = "BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU"
	validAuth   = "AAAAAAAAAAAAAAAAAAAAAA"
)

func TestSubscriptionValidateKeys(t *testing.T) {
	t.Parallel()

	good, _ := base64.RawURLEncoding.DecodeString(validP256dh)
	offCurve := append([]byte{0x04}, make([]byte, 64)...)
	compressed := append([]byte{0x02}, good[1:33]...)
	wrongPrefix := append([]byte{0x05}, good[1:]...)
	enc := base64.RawURLEncoding.EncodeToString

	tests := []struct {
		name, auth, p256dh string
		wantErr            bool
	}{
		{"valid", validAuth, validP256dh, false},
		{"valid padded", validAuth + "==", validP256dh + "=", false},
		{"auth not base64", "!!!!", validP256dh, true},
		{"auth too short", enc(make([]byte, 15)), validP256dh, true},
		{"auth too long", enc(make([]byte, 17)), validP256dh, true},
		{"p256dh not base64", validAuth, "***", true},
		{"p256dh compressed", validAuth, enc(compressed), true},
		{"p256dh wrong prefix", validAuth, enc(wrongPrefix), true},
		{"p256dh off curve", validAuth, enc(offCurve), true},
		{"p256dh short", validAuth, enc(good[:64]), true},
		{"legacy junk", "auth", "p256dh", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := webpush.Subscription{Endpoint: "https://example.com/p", Auth: tc.auth, P256dh: tc.p256dh}.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr && !errors.Is(err, webpush.ErrInvalidKeys) {
				t.Errorf("Validate() = %v, want ErrInvalidKeys", err)
			}
		})
	}
}

func TestSubscriptionValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		sub     webpush.Subscription
		wantErr []error
	}{
		{
			name: "valid",
			sub: webpush.Subscription{
				Endpoint: "https://example.com/push/1",
				Auth:     validAuth,
				P256dh:   validP256dh,
			},
		},
		{
			name: "missing endpoint",
			sub: webpush.Subscription{
				Auth:   validAuth,
				P256dh: validP256dh,
			},
			wantErr: []error{webpush.ErrNoEndpoint},
		},
		{
			name: "missing auth",
			sub: webpush.Subscription{
				Endpoint: "https://example.com/push/1",
				P256dh:   validP256dh,
			},
			wantErr: []error{webpush.ErrNoKeys},
		},
		{
			name: "missing p256dh",
			sub: webpush.Subscription{
				Endpoint: "https://example.com/push/1",
				Auth:     validAuth,
			},
			wantErr: []error{webpush.ErrNoKeys},
		},
		{
			name: "http endpoint",
			sub: webpush.Subscription{
				Endpoint: "http://example.com/push/1",
				Auth:     validAuth,
				P256dh:   validP256dh,
			},
			wantErr: []error{webpush.ErrInvalidEndpoint},
		},
		{
			name: "no host",
			sub: webpush.Subscription{
				Endpoint: "https:///push",
				Auth:     validAuth,
				P256dh:   validP256dh,
			},
			wantErr: []error{webpush.ErrInvalidEndpoint},
		},
		{
			name: "embedded credentials",
			sub: webpush.Subscription{ //nolint:gosec // negative test verifying embedded credentials are rejected
				Endpoint: "https://user:pw@example.com/push",
				Auth:     validAuth,
				P256dh:   validP256dh,
			},
			wantErr: []error{webpush.ErrInvalidEndpoint},
		},
		{
			name: "relative",
			sub: webpush.Subscription{
				Endpoint: "/push/1",
				Auth:     validAuth,
				P256dh:   validP256dh,
			},
			wantErr: []error{webpush.ErrInvalidEndpoint},
		},
		{
			name:    "missing everything",
			sub:     webpush.Subscription{},
			wantErr: []error{webpush.ErrNoEndpoint, webpush.ErrNoKeys},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tc.sub.Validate()
			if len(tc.wantErr) == 0 {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}

			for _, want := range tc.wantErr {
				if !errors.Is(err, want) {
					t.Errorf("Validate() = %v, want it to wrap %v", err, want)
				}
			}
		})
	}
}
