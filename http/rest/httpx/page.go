package httpx

import (
	"fmt"
	"net/http"

	"github.com/ralvarezdev/restkit"
)

// QueryPageSize reads the named query parameter as a page size, with def for a
// missing, malformed, or non-positive value and maxSize as the cap. See
// restkit.PageSize.
//
// Deprecated: call restkit.PageSize(r.URL.Query().Get(name), def, maxSize); no
// caller in the workspace uses this wrapper.
func QueryPageSize(r *http.Request, name string, def, maxSize int) int {
	return restkit.PageSize(r.URL.Query().Get(name), def, maxSize)
}

// QueryPageNumber reads the named query parameter as a 1-based page number,
// with def for a missing, malformed, or sub-1 value. See restkit.PageNumber.
//
// Deprecated: call restkit.PageNumber(r.URL.Query().Get(name), def); no caller
// in the workspace uses this wrapper.
func QueryPageNumber(r *http.Request, name string, def int) int {
	return restkit.PageNumber(r.URL.Query().Get(name), def)
}

// QueryPageSizeStrict reads the named query parameter as a page size, rejecting
// a malformed or out-of-range value. See restkit.PageSizeStrict.
//
// Deprecated: call restkit.PageSizeStrict(r.URL.Query().Get(name), def,
// maxSize); no caller in the workspace uses this wrapper.
func QueryPageSizeStrict(r *http.Request, name string, def, maxSize int) (int, error) {
	n, err := restkit.PageSizeStrict(r.URL.Query().Get(name), def, maxSize)
	if err != nil {
		return 0, fmt.Errorf("query %s: %w", name, err)
	}

	return n, nil
}

// QueryPageNumberStrict reads the named query parameter as a 1-based page
// number, rejecting a malformed or sub-1 value. See restkit.PageNumberStrict.
//
// Deprecated: call restkit.PageNumberStrict(r.URL.Query().Get(name), def); no
// caller in the workspace uses this wrapper.
func QueryPageNumberStrict(r *http.Request, name string, def int) (int, error) {
	n, err := restkit.PageNumberStrict(r.URL.Query().Get(name), def)
	if err != nil {
		return 0, fmt.Errorf("query %s: %w", name, err)
	}

	return n, nil
}
