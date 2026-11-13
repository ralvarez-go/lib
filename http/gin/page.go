package gin

import (
	"fmt"

	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/http/rest"
)

// QueryPageSize reads the named query parameter as a page size, with def for a
// missing, malformed, or non-positive value and maxSize as the cap. See
// rest.PageSize.
//
// Deprecated: call rest.PageSize(c.Query(name), def, maxSize); no caller in
// the workspace uses this wrapper.
func QueryPageSize(c *gin.Context, name string, def, maxSize int) int {
	return rest.PageSize(c.Query(name), def, maxSize)
}

// QueryPageNumber reads the named query parameter as a 1-based page number,
// with def for a missing, malformed, or sub-1 value. See rest.PageNumber.
//
// Deprecated: call rest.PageNumber(c.Query(name), def); no caller in the
// workspace uses this wrapper.
func QueryPageNumber(c *gin.Context, name string, def int) int {
	return rest.PageNumber(c.Query(name), def)
}

// QueryPageSizeStrict reads the named query parameter as a page size, rejecting
// a malformed or out-of-range value. See rest.PageSizeStrict.
//
// Deprecated: call rest.PageSizeStrict(c.Query(name), def, maxSize); no
// caller in the workspace uses this wrapper.
func QueryPageSizeStrict(c *gin.Context, name string, def, maxSize int) (int, error) {
	n, err := rest.PageSizeStrict(c.Query(name), def, maxSize)
	if err != nil {
		return 0, fmt.Errorf("query %s: %w", name, err)
	}

	return n, nil
}

// QueryPageNumberStrict reads the named query parameter as a 1-based page
// number, rejecting a malformed or sub-1 value. See rest.PageNumberStrict.
//
// Deprecated: call rest.PageNumberStrict(c.Query(name), def); no caller in
// the workspace uses this wrapper.
func QueryPageNumberStrict(c *gin.Context, name string, def int) (int, error) {
	n, err := rest.PageNumberStrict(c.Query(name), def)
	if err != nil {
		return 0, fmt.Errorf("query %s: %w", name, err)
	}

	return n, nil
}
