package restkit

import "strconv"

// PageSize parses a page-size query value. Empty, unparsable, or non-positive
// input yields def; a value above maxSize is clamped to maxSize. A maxSize <= 0
// means no cap. The lenient fallback (rather than an error) suits a page size, where a
// malformed value should not fail the whole request.
func PageSize(raw string, def, maxSize int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return def
	}
	if maxSize > 0 && n > maxSize {
		return maxSize
	}

	return n
}

// PageNumber parses a 1-based page number. Empty, unparsable, or a value below
// 1 yields def.
func PageNumber(raw string, def int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return def
	}

	return n
}
