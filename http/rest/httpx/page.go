package httpx

import (
	"net/http"

	"github.com/ralvarezdev/restkit"
)

// QueryPageSize reads the named query parameter as a page size, with def for a
// missing, malformed, or non-positive value and maxSize as the cap. See
// restkit.PageSize.
func QueryPageSize(r *http.Request, name string, def, maxSize int) int {
	return restkit.PageSize(r.URL.Query().Get(name), def, maxSize)
}

// QueryPageNumber reads the named query parameter as a 1-based page number,
// with def for a missing, malformed, or sub-1 value. See restkit.PageNumber.
func QueryPageNumber(r *http.Request, name string, def int) int {
	return restkit.PageNumber(r.URL.Query().Get(name), def)
}
