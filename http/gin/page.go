package ginkit

import (
	"fmt"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit"
)

// QueryPageSize reads the named query parameter as a page size, with def for a
// missing, malformed, or non-positive value and maxSize as the cap. See
// restkit.PageSize.
func QueryPageSize(c *gin.Context, name string, def, maxSize int) int {
	return restkit.PageSize(c.Query(name), def, maxSize)
}

// QueryPageNumber reads the named query parameter as a 1-based page number,
// with def for a missing, malformed, or sub-1 value. See restkit.PageNumber.
func QueryPageNumber(c *gin.Context, name string, def int) int {
	return restkit.PageNumber(c.Query(name), def)
}

// QueryPageSizeStrict reads the named query parameter as a page size, rejecting
// a malformed or out-of-range value. See restkit.PageSizeStrict.
func QueryPageSizeStrict(c *gin.Context, name string, def, maxSize int) (int, error) {
	n, err := restkit.PageSizeStrict(c.Query(name), def, maxSize)
	if err != nil {
		return 0, fmt.Errorf("query %s: %w", name, err)
	}

	return n, nil
}

// QueryPageNumberStrict reads the named query parameter as a 1-based page
// number, rejecting a malformed or sub-1 value. See restkit.PageNumberStrict.
func QueryPageNumberStrict(c *gin.Context, name string, def int) (int, error) {
	n, err := restkit.PageNumberStrict(c.Query(name), def)
	if err != nil {
		return 0, fmt.Errorf("query %s: %w", name, err)
	}

	return n, nil
}
