package outbox

import "time"

// Backoff is the delay before the retry that follows the given failed attempt
// (1-based): base, 2x base, 4x base ... capped at limit, then spread with equal
// jitter so events that failed together do not retry together.
//
// Equal jitter keeps the lower half of the delay fixed and adds a random share of
// the upper half, so the result is never above limit. rand returns a value in [0, 1);
// anything outside is clamped. Attempts below 1 count as the first.
func Backoff(attempts int, base, limit time.Duration, rand func() float64) time.Duration {
	delay := base
	for i := 1; i < attempts && delay < limit; i++ {
		delay *= 2
	}
	delay = min(delay, limit)

	half := delay / 2
	share := min(max(rand(), 0), 1)

	return half + time.Duration(share*float64(delay-half))
}
