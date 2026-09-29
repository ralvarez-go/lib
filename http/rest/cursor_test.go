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

func TestCursorSep_roundTripAndCompatWithPipeCursors(t *testing.T) {
	t.Parallel()

	// A cursor a service issued before adopting restkit: base64url("sort|id").
	const legacy = "MjAyNi0wOS0yOXwwMUo5WA" // 2026-09-29|01J9X

	gotSort, gotID, err := restkit.DecodeCursorSep(legacy, "|")
	if err != nil || gotSort != "2026-09-29" || gotID != "01J9X" {
		t.Fatalf("legacy decode = (%q, %q, %v)", gotSort, gotID, err)
	}
	if got := restkit.EncodeCursorSep("2026-09-29", "01J9X", "|"); got != legacy {
		t.Fatalf("encode = %q, want the legacy token %q", got, legacy)
	}
}

func TestCursorSep_emptySepIsTheDefault(t *testing.T) {
	t.Parallel()

	if restkit.EncodeCursorSep("a", "b", "") != restkit.EncodeCursor("a", "b") {
		t.Fatal("empty separator must match EncodeCursor")
	}
	if _, _, err := restkit.DecodeCursorSep(restkit.EncodeCursor("a", "b"), ""); err != nil {
		t.Fatalf("decode with the default separator: %v", err)
	}
}

func TestCursorSep_tokenFromAnotherSeparatorIsInvalid(t *testing.T) {
	t.Parallel()

	if _, _, err := restkit.DecodeCursorSep(
		restkit.EncodeCursor("a", "b"),
		"|",
	); !errors.Is(
		err,
		restkit.ErrInvalidCursor,
	) {
		t.Fatalf("err = %v, want ErrInvalidCursor", err)
	}
}
