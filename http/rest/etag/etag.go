// Package etag encodes weak HTTP ETags from a resource's last-modified time and
// compares them against If-None-Match and If-Match values. It is stdlib-only
// and framework-agnostic; the caller reads and writes the headers.
//
// The tag is the timestamp itself, not a hash of the body. It is reversible, so
// an If-Match value decodes straight back into the timestamp a compare-and-swap
// UPDATE needs (WHERE updated_at = $1), with no extra lookup and no gap between
// checking the version and writing it. Use a timestamp the database stores
// exactly, such as Postgres timestamptz at microsecond precision, so a value
// read back from the database round-trips byte for byte.
package etag

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

const (
	weakPrefix = `W/`
	quote      = `"`
	anyTag     = `*`

	// weakHashBytes is how many bytes of the SHA-256 digest Weak keeps: 128 bits,
	// far beyond what telling cache variants apart needs, in 32 hex characters.
	weakHashBytes = 16
)

// Encode returns the weak ETag for a resource last modified at t, for example
// W/"2026-09-29T10:15:30.123456Z". The time is normalised to UTC.
func Encode(t time.Time) string {
	return weakPrefix + quote + t.UTC().Format(time.RFC3339Nano) + quote
}

// Weak returns a weak ETag derived from parts, for a response whose content is
// determined by a few inputs rather than by one timestamp: a profile id, the
// time its data last changed and the query string, say. The same parts always
// give the same tag, and a change to any part gives a different one.
//
// Each part is hashed with its length, so ("ab", "c") and ("a", "bc") differ.
// The tag is opaque and cannot be decoded; use Encode and Decode for a tag that
// must turn back into a timestamp. Match compares either kind.
func Weak(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(strconv.Itoa(len(p)) + ":"))
		h.Write([]byte(p))
	}

	return weakPrefix + quote + hex.EncodeToString(h.Sum(nil)[:weakHashBytes]) + quote
}

// Decode parses a tag produced by Encode, such as an If-Match value, back into
// its timestamp. It reports false when raw is not a weak tag holding an
// RFC 3339 time. A strong tag ("...") is rejected: it did not come from Encode.
//
// RFC 9110 asks for strong comparison with If-Match, which a weak tag can never
// satisfy. Decode is the compare-and-swap escape hatch for tags this package
// issued, where the timestamp is the version.
func Decode(raw string) (time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	inner, ok := strings.CutPrefix(trimmed, weakPrefix+quote)
	if !ok {
		return time.Time{}, false
	}
	inner, ok = strings.CutSuffix(inner, quote)
	if !ok {
		return time.Time{}, false
	}

	parsed, err := time.Parse(time.RFC3339Nano, inner)
	if err != nil {
		return time.Time{}, false
	}

	return parsed, true
}

// Match reports whether header, an If-None-Match value, lists tag under the weak
// comparison RFC 9110 section 13.1.2 prescribes for it: the W/ prefix is
// ignored, so W/"a" matches "a". The header may hold several comma-separated
// tags, or "*", which matches any current representation. A true result means
// the client's copy is current, so a GET answers 304 Not Modified.
//
// An empty header or an empty tag never matches.
func Match(header, tag string) bool {
	header = strings.TrimSpace(header)
	if header == "" || tag == "" {
		return false
	}
	if header == anyTag {
		return true
	}
	want := opaque(tag)

	for header != "" {
		header = strings.TrimLeft(header, " \t,")
		if header == "" {
			break
		}
		header = strings.TrimPrefix(header, weakPrefix)
		rest, ok := strings.CutPrefix(header, quote)
		if !ok {
			return false // not a list of quoted tags; refuse rather than guess
		}
		value, after, closed := strings.Cut(rest, quote)
		if !closed {
			return false
		}
		if value == want {
			return true
		}
		header = after
	}

	return false
}

// opaque returns the tag's quoted value without its W/ prefix or quotes.
func opaque(tag string) string {
	tag = strings.TrimSpace(tag)
	tag = strings.TrimPrefix(tag, weakPrefix)
	tag = strings.TrimPrefix(tag, quote)

	return strings.TrimSuffix(tag, quote)
}
