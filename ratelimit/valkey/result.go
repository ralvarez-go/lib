package valkey

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"

	"go.ralva.dev/lib/ratelimit"
)

// replyFields is the number of elements in the script reply:
// {allowed, remaining, retry_after}. A fourth element, reset, is optional.
const replyFields = 3

// reply is the decoded {allowed, remaining, retry_after} reply shared by the
// token-bucket and GCRA scripts; reset is present when the script sent a fourth
// element.
type reply struct {
	allowed    int64
	remaining  float64
	retryAfter float64
	reset      float64
	hasReset   bool
}

func decodeReply(fields []valkey.ValkeyMessage) (reply, error) {
	if len(fields) < replyFields {
		return reply{}, fmt.Errorf("valkey: allow: unexpected reply length %d", len(fields))
	}
	allowed, err := fields[0].ToInt64()
	if err != nil {
		return reply{}, fmt.Errorf("valkey: parse allowed: %w", err)
	}
	remaining, err := parseFloatField(fields[1], "remaining")
	if err != nil {
		return reply{}, err
	}
	retryAfter, err := parseFloatField(fields[2], "retry_after")
	if err != nil {
		return reply{}, err
	}
	out := reply{allowed: allowed, remaining: remaining, retryAfter: retryAfter}
	if len(fields) > replyFields {
		if reset, resetErr := parseFloatField(fields[replyFields], "reset"); resetErr == nil {
			out.reset, out.hasReset = reset, true
		}
	}

	return out, nil
}

// parseResult decodes the {allowed, remaining, retry_after} reply shared by
// the token-bucket and GCRA scripts. remaining may be fractional (token
// bucket) and is rounded down; it is never negative.
// An optional fourth element (reset seconds) is decoded when present and
// well-formed and ignored otherwise, so older three-element replies keep
// working. limit is stamped into Result.Limit.
func parseResult(resp valkey.ValkeyResult, limit int) (ratelimit.Result, error) {
	fields, err := resp.ToArray()
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: allow: %w", err)
	}
	decoded, err := decodeReply(fields)
	if err != nil {
		return ratelimit.Result{}, err
	}

	var reset time.Duration
	if decoded.hasReset && decoded.reset > 0 {
		reset = time.Duration(decoded.reset * float64(time.Second))
	}

	return ratelimit.Result{
		Limit:      limit,
		Reset:      reset,
		Allowed:    decoded.allowed == 1,
		Remaining:  int(math.Max(0, decoded.remaining)),
		RetryAfter: time.Duration(decoded.retryAfter * float64(time.Second)),
	}, nil
}

func parseFloatField(msg valkey.ValkeyMessage, name string) (float64, error) {
	str, err := msg.ToString()
	if err != nil {
		return 0, fmt.Errorf("valkey: parse %s: %w", name, err)
	}
	f, err := strconv.ParseFloat(str, 64)
	if err != nil {
		return 0, fmt.Errorf("valkey: parse %s: %w", name, err)
	}
	return f, nil
}
