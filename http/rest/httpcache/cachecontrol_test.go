package httpcache

import (
	"testing"
	"time"
)

func TestParseCacheControl(t *testing.T) {
	t.Parallel()
	tests := []struct {
		value       string
		wantMaxAge  time.Duration
		wantNoStore bool
	}{
		{value: "", wantMaxAge: 0, wantNoStore: false},
		{value: "private, max-age=60", wantMaxAge: time.Minute, wantNoStore: false},
		{value: `max-age="120"`, wantMaxAge: 2 * time.Minute, wantNoStore: false},
		{value: "no-store", wantMaxAge: 0, wantNoStore: true},
		{value: "max-age=abc", wantMaxAge: 0, wantNoStore: false},
		{value: "MAX-AGE=1", wantMaxAge: time.Second, wantNoStore: false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Parallel()
			got := parseCacheControl(tt.value)
			if got.maxAge != tt.wantMaxAge || got.noStore != tt.wantNoStore {
				t.Fatalf("parseCacheControl(%q) = %+v, want maxAge %v noStore %v",
					tt.value, got, tt.wantMaxAge, tt.wantNoStore)
			}
		})
	}
}
