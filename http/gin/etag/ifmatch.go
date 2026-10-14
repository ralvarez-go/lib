package etag

import (
	"net/http"
	"strings"
	"time"

	"github.com/ralvarezdev/ginkit"

	"github.com/gin-gonic/gin"

	"github.com/ralvarezdev/restkit/etag"
	"github.com/ralvarezdev/restkit/problem"
)

const (
	headerIfMatch = "If-Match"

	msgPreconditionFailed = "the resource changed since the version in If-Match; reload it and retry"
)

// IfMatch enforces an If-Match precondition (RFC 9110 section 13.1.1) on a
// state-changing request, for a resource whose version is its last-modified
// time current. It reports whether the handler may go on.
//
// A request without If-Match goes on: the guard is opt-in, so clients that do
// not send it keep working. "*" goes on too, since the resource exists. Any
// other value must list etag.Encode(current); a tag from etag.Weak, a strong
// tag, or anything unparseable cannot be a version and fails, rather than being
// guessed at. A failed precondition aborts with 412 Precondition Failed as a
// problem and sets ETag to etag.Encode(current), so the client can refetch and
// reconcile; no write has happened.
//
// This is a compare against a tag this package's etag issued, where the
// timestamp is the version. For a stricter guarantee, make the write itself
// conditional (UPDATE ... WHERE updated_at = $1) and map zero rows to the same
// 412; this check alone leaves a window between the compare and the write.
//
// Load the resource first so current is its stored time; the time is compared
// with Equal, so a monotonic reading or another zone does not matter. Give it a
// timestamp the database keeps exactly, such as a Postgres timestamptz at
// microsecond precision, so what a client read back is what current holds.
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
	ginkit.AbortProblem(c, problem.FromStatus(http.StatusPreconditionFailed, msgPreconditionFailed))

	return false
}
