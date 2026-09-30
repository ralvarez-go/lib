package valkey

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/ralvarezdev/ratelimit"
)

// replyFields is the number of elements in the script reply:
// {allowed, remaining, retry_after}.
const replyFields = 3

// parseResult decodes the {allowed, remaining, retry_after} reply shared by
// the token-bucket and GCRA scripts. remaining may be fractional (token
// bucket) and is rounded down; it is never negative.
func parseResult(resp valkey.ValkeyResult) (ratelimit.Result, error) {
	fields, err := resp.ToArray()
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: allow: %w", err)
	}
	if len(fields) < replyFields {
		return ratelimit.Result{}, fmt.Errorf("valkey: allow: unexpected reply length %d", len(fields))
	}

	allowed, err := fields[0].ToInt64()
	if err != nil {
		return ratelimit.Result{}, fmt.Errorf("valkey: parse allowed: %w", err)
	}
	remaining, err := parseFloatField(fields[1], "remaining")
	if err != nil {
		return ratelimit.Result{}, err
	}
	retryAfter, err := parseFloatField(fields[2], "retry_after")
	if err != nil {
		return ratelimit.Result{}, err
	}

	return ratelimit.Result{
		Allowed:    allowed == 1,
		Remaining:  int(math.Max(0, remaining)),
		RetryAfter: time.Duration(retryAfter * float64(time.Second)),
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
