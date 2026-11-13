package restkit

import (
	"fmt"
	"strconv"
)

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

// ClampPageSize applies a default and a cap to a page size that is already an
// int, for services whose request type carries the size as a number rather than
// a query string. A size of zero or less yields def; a size above maxSize is
// clamped to maxSize. A maxSize <= 0 means no cap. It is PageSize without the
// parsing.
func ClampPageSize(n, def, maxSize int) int {
	if n <= 0 {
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

// PageSizeStrict is PageSize for callers that reject a bad page size instead of
// falling back: an empty value returns def, but a malformed, non-positive, or
// over-maxSize value is an error.
func PageSizeStrict(raw string, def, maxSize int) (int, error) {
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("restkit: invalid page size %q", raw)
	}
	if n < 1 {
		return 0, fmt.Errorf("restkit: page size %d must be at least 1", n)
	}
	if maxSize > 0 && n > maxSize {
		return 0, fmt.Errorf("restkit: page size %d exceeds the maximum of %d", n, maxSize)
	}

	return n, nil
}

// PageNumberStrict is PageNumber for callers that reject a bad page number: an
// empty value returns def, but a malformed or sub-1 value is an error.
func PageNumberStrict(raw string, def int) (int, error) {
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("restkit: invalid page number %q", raw)
	}
	if n < 1 {
		return 0, fmt.Errorf("restkit: page number %d must be at least 1", n)
	}

	return n, nil
}
