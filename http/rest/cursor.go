package restkit

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
)

// fieldSep separates the sort value from the tiebreaker id inside the decoded
// token. The unit separator is not expected in dates, names or decimal amounts.
const fieldSep = "\x1f"

// ErrInvalidCursor is returned when a cursor token cannot be decoded.
var ErrInvalidCursor = errors.New("restkit: invalid cursor")

// EncodeCursor builds an opaque cursor token from a sort value and a
// tiebreaker id, for keyset pagination (WHERE (sort, id) < (?, ?)). Pass an
// empty id for single-column cursors. It only encodes; each store owns what
// the sort value means and how to build its own WHERE clause.
func EncodeCursor(sortValue, id string) string {
	return EncodeCursorSep(sortValue, id, fieldSep)
}

// EncodeCursorSep is EncodeCursor with a caller-chosen separator, for services
// that already handed out cursors joined by something else (a "|", say) and
// cannot invalidate them. An empty sep means the default.
//
// The token is base64url of sortValue+sep+id, and DecodeCursorSep splits at the
// first sep. So sep must not occur in any sort value: a value that contains it
// decodes into the wrong pair. The default unit separator is safe for dates,
// names and amounts; a printable one such as "|" is not safe for free text.
func EncodeCursorSep(sortValue, id, sep string) string {
	if sep == "" {
		sep = fieldSep
	}

	return base64.RawURLEncoding.EncodeToString([]byte(sortValue + sep + id))
}

// DecodeCursor reverses EncodeCursor.
//
//nolint:gocritic // (sortValue, id, error) are self-explanatory; named results would trip nonamedreturns
func DecodeCursor(token string) (string, string, error) {
	return DecodeCursorSep(token, fieldSep)
}

// DecodeCursorSep reverses EncodeCursorSep. An empty sep means the default.
//
//nolint:gocritic // (sortValue, id, error) are self-explanatory; named results would trip nonamedreturns
func DecodeCursorSep(token, sep string) (string, string, error) {
	if sep == "" {
		sep = fieldSep
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrInvalidCursor, err)
	}

	sortValue, id, ok := strings.Cut(string(raw), sep)
	if !ok {
		return "", "", ErrInvalidCursor
	}

	return sortValue, id, nil
}

// timeCursorSep joins the timestamp and the id in a time cursor. It is the
// separator the services' time-ordered listings already hand out, so tokens in
// flight survive a move to EncodeTimeCursor.
const timeCursorSep = "|"

// EncodeTimeCursor builds the opaque cursor of a listing ordered by a
// timestamp with an id tiebreaker (created_at, id). The time is written in UTC
// as RFC 3339 with nanoseconds, so it round-trips exactly. The token is
// base64url of "<time>|<id>", the same shape EncodeCursorSep(…, "|") makes.
func EncodeTimeCursor(at time.Time, id string) string {
	return EncodeCursorSep(at.UTC().Format(time.RFC3339Nano), id, timeCursorSep)
}

// DecodeTimeCursor reverses EncodeTimeCursor. An empty token is the first page
// and returns the zero time, an empty id and no error. A token that is not
// base64url, has no separator, carries an unparsable time or an empty id is
// ErrInvalidCursor.
func DecodeTimeCursor(token string) (time.Time, string, error) {
	if token == "" {
		return time.Time{}, "", nil
	}

	raw, id, err := DecodeCursorSep(token, timeCursorSep)
	if err != nil {
		return time.Time{}, "", err
	}

	at, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil || id == "" {
		return time.Time{}, "", ErrInvalidCursor
	}

	return at, id, nil
}
