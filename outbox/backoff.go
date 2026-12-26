package outbox

import "time"

// Delay is the delay before the retry that follows the given failed attempt
// (1-based): base, 2x base, 4x base ... capped at limit. Attempts below 1 count as
// the first. It carries no jitter, so it is also the schedule to show an operator.
func Delay(attempts int, base, limit time.Duration) time.Duration {
	if base <= 0 || limit <= 0 || attempts <= 1 {
		return min(base, limit)
	}
	delay := base
	for i := 1; i < attempts && delay < limit; i++ {
		if delay > limit/2 {
			return limit
		}
		delay *= 2
	}

	return min(delay, limit)
}

// Jitter spreads a delay over its upper half ("equal jitter": half the delay plus a
// random share of the other half), so events that failed together do not retry
// together. The result never exceeds delay. rand returns a value in [0, 1); anything
// outside is clamped.
func Jitter(delay time.Duration, rand func() float64) time.Duration {
	half := delay / 2
	share := min(max(rand(), 0), 1)

	return half + time.Duration(share*float64(delay-half))
}

// Backoff is Jitter(Delay(attempts, base, limit), rand): the exponential delay with
// equal jitter, never above limit.
func Backoff(attempts int, base, limit time.Duration, rand func() float64) time.Duration {
	return Jitter(Delay(attempts, base, limit), rand)
}
