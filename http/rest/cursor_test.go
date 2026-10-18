package restkit_test

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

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

func TestTimeCursor_roundTrip(t *testing.T) {
	t.Parallel()

	local := time.FixedZone("UTC+5", 5*60*60)
	tests := []struct {
		name string
		at   time.Time
		id   string
	}{
		{name: "utc with nanoseconds", at: time.Date(2026, 10, 17, 8, 30, 15, 123456789, time.UTC), id: "01J9X"},
		{name: "other zone is normalised", at: time.Date(2026, 10, 17, 13, 30, 15, 5, local), id: "id-2"},
		{name: "uuid id", at: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), id: "0192f1c2-aaaa-7bbb-8ccc-ddddeeeeffff"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			gotAt, gotID, err := restkit.DecodeTimeCursor(restkit.EncodeTimeCursor(tc.at, tc.id))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !gotAt.Equal(tc.at) || gotID != tc.id {
				t.Fatalf("round trip = (%v, %q), want (%v, %q)", gotAt, gotID, tc.at, tc.id)
			}
			if gotAt.Location() != time.UTC {
				t.Fatalf("decoded location = %v, want UTC", gotAt.Location())
			}
		})
	}
}

func TestEncodeTimeCursor_matchesTheServicesToken(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 10, 17, 8, 30, 15, 0, time.UTC)
	want := base64.RawURLEncoding.EncodeToString([]byte("2026-10-17T08:30:15Z|abc"))
	if got := restkit.EncodeTimeCursor(at, "abc"); got != want {
		t.Fatalf("EncodeTimeCursor = %q, want %q", got, want)
	}
}

func TestDecodeTimeCursor_firstPage(t *testing.T) {
	t.Parallel()

	at, id, err := restkit.DecodeTimeCursor("")
	if err != nil || !at.IsZero() || id != "" {
		t.Fatalf("empty token = (%v, %q, %v), want zero values and no error", at, id, err)
	}
}

func TestDecodeTimeCursor_invalid(t *testing.T) {
	t.Parallel()

	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	tests := []struct{ name, token string }{
		{name: "not base64", token: "!!!"},
		{name: "no separator", token: enc("2026-10-17T08:30:15Z")},
		{name: "bad time", token: enc("yesterday|abc")},
		{name: "empty id", token: enc("2026-10-17T08:30:15Z|")},
		{name: "empty time", token: enc("|abc")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if _, _, err := restkit.DecodeTimeCursor(tc.token); !errors.Is(err, restkit.ErrInvalidCursor) {
				t.Fatalf("err = %v, want ErrInvalidCursor", err)
			}
		})
	}
}
