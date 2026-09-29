package ginkit

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit/etag"
)

const (
	headerETag         = "ETag"
	headerCacheControl = "Cache-Control"
	headerIfNoneMatch  = "If-None-Match"
)

// NotModified sets the response's ETag to tag, and its Cache-Control when
// cacheControl is not empty, then reports whether the request is a conditional
// GET or HEAD whose If-None-Match already lists tag. When it returns true the
// request has been aborted with 304 Not Modified and the handler must return
// without writing a body, before doing the work the tag lets it skip.
//
// The headers go on the 304 too, as RFC 9110 section 15.4.5 asks. The comparison
// is restkit/etag.Match, the weak comparison of section 13.1.2, so a tag a proxy
// has rewritten to its strong form, a list of tags and "*" all count. Other
// methods never get a 304 (a match there is a precondition failure, not a cache
// hit), but still get the headers.
//
// Build the tag with etag.Encode from a last-modified time or etag.Weak from
// the inputs that determine the response.
func NotModified(c *gin.Context, tag, cacheControl string) bool {
	h := c.Writer.Header()
	h.Set(headerETag, tag)
	if cacheControl != "" {
		h.Set(headerCacheControl, cacheControl)
	}

	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		return false
	}
	if !etag.Match(c.GetHeader(headerIfNoneMatch), tag) {
		return false
	}
	c.AbortWithStatus(http.StatusNotModified)

	return true
}
