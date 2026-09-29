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
	return base64.RawURLEncoding.EncodeToString([]byte(sortValue + fieldSep + id))
}

// DecodeCursor reverses EncodeCursor.
//
//nolint:gocritic // (sortValue, id, error) are self-explanatory; named results would trip nonamedreturns
func DecodeCursor(token string) (string, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrInvalidCursor, err)
	}

	sortValue, id, ok := strings.Cut(string(raw), fieldSep)
	if !ok {
		return "", "", ErrInvalidCursor
	}

	return sortValue, id, nil
}
