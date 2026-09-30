package ginkit

import (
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
