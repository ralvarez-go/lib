package webpush_test

import (
	"errors"
	"testing"

	"github.com/ralvarezdev/webpush"
)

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
				Auth:     "auth",
				P256dh:   "p256dh",
			},
		},
		{
			name: "missing endpoint",
			sub: webpush.Subscription{
				Auth:   "auth",
				P256dh: "p256dh",
			},
			wantErr: []error{webpush.ErrNoEndpoint},
		},
		{
			name: "missing auth",
			sub: webpush.Subscription{
				Endpoint: "https://example.com/push/1",
				P256dh:   "p256dh",
			},
			wantErr: []error{webpush.ErrNoKeys},
		},
		{
			name: "missing p256dh",
			sub: webpush.Subscription{
				Endpoint: "https://example.com/push/1",
				Auth:     "auth",
			},
			wantErr: []error{webpush.ErrNoKeys},
		},
		{
			name: "http endpoint",
			sub: webpush.Subscription{
				Endpoint: "http://example.com/push/1",
				Auth:     "auth",
				P256dh:   "p256dh",
			},
			wantErr: []error{webpush.ErrInvalidEndpoint},
		},
		{
			name: "no host",
			sub: webpush.Subscription{
				Endpoint: "https:///push",
				Auth:     "auth",
				P256dh:   "p256dh",
			},
			wantErr: []error{webpush.ErrInvalidEndpoint},
		},
		{
			name: "embedded credentials",
			sub: webpush.Subscription{
				Endpoint: "https://user:pw@example.com/push",
				Auth:     "auth",
				P256dh:   "p256dh",
			},
			wantErr: []error{webpush.ErrInvalidEndpoint},
		},
		{
			name: "relative",
			sub: webpush.Subscription{
				Endpoint: "/push/1",
				Auth:     "auth",
				P256dh:   "p256dh",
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
