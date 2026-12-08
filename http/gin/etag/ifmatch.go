package etag

import (
	"net/http"
	"strings"
	"time"

	ginlib "go.ralva.dev/lib/http/gin"

	"github.com/gin-gonic/gin"

	"go.ralva.dev/lib/http/rest/etag"
	"go.ralva.dev/lib/http/rest/problem"
)

const (
	headerIfMatch = "If-Match"

	msgPreconditionFailed = "the resource changed since the version in If-Match; reload it and retry"
)

// IfMatch enforces an If-Match precondition (RFC 9110 13.1.1) on a
// state-changing request whose version is the resource's last-modified time.
// It reports whether the handler may go on.
//
// A missing If-Match, or "*", goes on. Any other value must list
// etag.Encode(current); a weak, foreign or unparseable tag fails rather than
// being guessed at. A failure aborts with 412 and sets ETag to
// etag.Encode(current) so the client can refetch; no write has happened.
//
// The compare and the write are separate, so a concurrent write can slip
// between them. For a strict guarantee make the write conditional
// (UPDATE ... WHERE updated_at = $1) and map zero rows to the same 412.
// Load the resource first and keep the timestamp at a precision the database
// returns exactly (Postgres timestamptz, microseconds).
func IfMatch(c *gin.Context, current time.Time) bool {
	header := strings.TrimSpace(c.GetHeader(headerIfMatch))
	if header == "" || header == "*" {
		return true
	}
	for raw := range strings.SplitSeq(header, ",") {
		if version, ok := etag.Decode(raw); ok && version.Equal(current) {
			return true
		}
	}

	c.Writer.Header().Set(headerETag, etag.Encode(current))
	ginlib.AbortProblem(c, problem.FromStatus(http.StatusPreconditionFailed, msgPreconditionFailed))

	return false
}
