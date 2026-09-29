package restkit

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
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
