package valkey

// This file is the Valkey key namespace: every prefix and the constructor for
// each limiter algorithm live here, so a key cannot drift between its read and
// write paths. Call sites build keys through the constructors below, never by
// concatenating literals.

const (
	keyPrefix     = "ratelimit:"
	gcraKeyPrefix = "ratelimit:gcra:"
)

// limiterKey is the token-bucket counter key for a subject.
func limiterKey(key string) string { return keyPrefix + key }

// gcraKey is the GCRA state key for a subject.
func gcraKey(key string) string { return gcraKeyPrefix + key }
