package etag_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ralvarezdev/restkit/etag"
)

func TestEncodeDecode_roundTripsMicrosecondPrecision(t *testing.T) {
	t.Parallel()

	// Microsecond precision is what Postgres timestamptz stores, so a value read
	// from the database must come back equal or every compare-and-swap misses.
	want := time.Date(2026, 9, 29, 10, 15, 30, 123456000, time.UTC)

	got, ok := etag.Decode(etag.Encode(want))
	if !ok || !got.Equal(want) {
		t.Fatalf("Decode(Encode(t)) = (%v, %v), want (%v, true)", got, ok, want)
	}
}

func TestEncode_isWeakQuotedUTC(t *testing.T) {
	t.Parallel()

	local := time.Date(2026, 9, 29, 12, 0, 0, 0, time.FixedZone("x", 2*3600))
	if got, want := etag.Encode(local), `W/"2026-09-29T10:00:00Z"`; got != want {
		t.Fatalf("Encode = %q, want %q", got, want)
	}
}

func TestDecode_rejectsWhatEncodeDidNotProduce(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{
		"", `"2026-09-29T10:00:00Z"`, `W/"not-a-time"`, "2026-09-29T10:00:00Z", `W/"2026-09-29T10:00:00Z`, `W/2026`,
	} {
		if _, ok := etag.Decode(raw); ok {
			t.Errorf("Decode(%q) accepted, want rejected", raw)
		}
	}
}

func TestDecode_toleratesSurroundingSpace(t *testing.T) {
	t.Parallel()

	if _, ok := etag.Decode(` W/"2026-09-29T10:00:00Z" `); !ok {
		t.Fatal("Decode rejected a tag with surrounding whitespace")
	}
}

func TestMatch(t *testing.T) {
	t.Parallel()

	const tag = `W/"2026-09-29T10:00:00Z"`
	tests := []struct {
		name, header string
		want         bool
	}{
		{"same weak tag", tag, true},
		{"strong form of the same value", `"2026-09-29T10:00:00Z"`, true},
		{"star matches any representation", "*", true},
		{"star with padding", "  * ", true},
		{"list containing the tag", `"other", W/"2026-09-29T10:00:00Z"`, true},
		{"list, tag first", `W/"2026-09-29T10:00:00Z",W/"other"`, true},
		{"different value", `W/"2026-09-29T10:00:01Z"`, false},
		{"list without the tag", `"a", W/"b"`, false},
		{"empty header", "", false},
		{"bare token, not a tag", "2026-09-29T10:00:00Z", false},
		{"unterminated quote", `W/"2026-09-29T10:00:00Z`, false},
		{"comma inside a quoted tag is not a separator", `"a,b", W/"2026-09-29T10:00:00Z"`, true},
	}
	for _, tc := range tests {
		if got := etag.Match(tc.header, tag); got != tc.want {
			t.Errorf("%s: Match(%q) = %v, want %v", tc.name, tc.header, got, tc.want)
		}
	}
}

func TestMatch_emptyTagNeverMatches(t *testing.T) {
	t.Parallel()

	if etag.Match("*", "") || etag.Match(`""`, "") {
		t.Fatal("an empty tag must not match, even against *")
	}
}

func TestWeak_isDeterministicAndWeak(t *testing.T) {
	t.Parallel()

	a, b := etag.Weak(
		"profile-1",
		"2026-09-29T10:00:00Z",
		"from=2026-01-01",
	), etag.Weak(
		"profile-1",
		"2026-09-29T10:00:00Z",
		"from=2026-01-01",
	)
	if a != b {
		t.Fatalf("same parts gave %q and %q", a, b)
	}
	if !strings.HasPrefix(a, `W/"`) || !strings.HasSuffix(a, `"`) {
		t.Fatalf("Weak = %q, want a weak quoted tag", a)
	}
	if _, ok := etag.Decode(a); ok {
		t.Errorf("Decode accepted %q, but a hash tag holds no timestamp", a)
	}
}

func TestWeak_anyPartChangesTheTag(t *testing.T) {
	t.Parallel()

	base := etag.Weak("p1", "t1", "q1")
	for name, other := range map[string]string{
		"first part":  etag.Weak("p2", "t1", "q1"),
		"middle part": etag.Weak("p1", "t2", "q1"),
		"last part":   etag.Weak("p1", "t1", "q2"),
		"fewer parts": etag.Weak("p1", "t1"),
		"more parts":  etag.Weak("p1", "t1", "q1", ""),
	} {
		if other == base {
			t.Errorf("changing the %s left the tag unchanged", name)
		}
	}
}

func TestWeak_partBoundariesMatter(t *testing.T) {
	t.Parallel()

	if etag.Weak("ab", "c") == etag.Weak("a", "bc") {
		t.Fatal(`("ab","c") and ("a","bc") collide: parts are not delimited`)
	}
	if etag.Weak("a", "") == etag.Weak("", "a") {
		t.Fatal(`("a","") and ("","a") collide`)
	}
}

func TestWeak_matchesItselfUnderMatch(t *testing.T) {
	t.Parallel()

	tag := etag.Weak("p1", "t1")
	if !etag.Match(tag, tag) || !etag.Match(strings.TrimPrefix(tag, "W/"), tag) {
		t.Fatalf("Match does not accept %q or its strong form", tag)
	}
}
