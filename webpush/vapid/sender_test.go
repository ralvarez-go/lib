package vapid

import "testing"

func TestVapidSubscriber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		subscriber string
		want       string
	}{
		{name: "already mailto-prefixed", subscriber: "mailto:ops@example.com", want: "ops@example.com"},
		{name: "bare email", subscriber: "ops@example.com", want: "ops@example.com"},
		{name: "https URL", subscriber: "https://example.com", want: "https://example.com"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := vapidSubscriber(tc.subscriber); got != tc.want {
				t.Errorf("vapidSubscriber(%q) = %q, want %q", tc.subscriber, got, tc.want)
			}
		})
	}
}
