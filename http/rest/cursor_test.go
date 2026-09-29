package restkit_test

import (
	"errors"
	"testing"

	"github.com/ralvarezdev/restkit"
)

func TestCursor_roundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct{ sortValue, id string }{
		{"2026-09-29", "01J9X"},
		{"99.50", ""},
		{"", ""},
		{"with|pipes and spaces", "id"},
	}
	for _, tc := range tests {
		gotSort, gotID, err := restkit.DecodeCursor(restkit.EncodeCursor(tc.sortValue, tc.id))
		if err != nil {
			t.Fatalf("decode(%q, %q): %v", tc.sortValue, tc.id, err)
		}
		if gotSort != tc.sortValue || gotID != tc.id {
			t.Fatalf("round trip = (%q, %q), want (%q, %q)", gotSort, gotID, tc.sortValue, tc.id)
		}
	}
}

func TestDecodeCursor_invalid(t *testing.T) {
	t.Parallel()

	for _, token := range []string{"!!!not base64!!!", "bm9zZXA"} { // second: valid base64, no separator
		if _, _, err := restkit.DecodeCursor(token); !errors.Is(err, restkit.ErrInvalidCursor) {
			t.Fatalf("DecodeCursor(%q) err = %v, want ErrInvalidCursor", token, err)
		}
	}
}
