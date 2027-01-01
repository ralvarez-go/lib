package gin

// Header names shared by the middleware subpackages (cors, idempotency,
// ratelimit), kept in the root so none of them imports a sibling.
const (
	// HeaderContentType names the Content-Type header.
	HeaderContentType = "Content-Type"
	// DefaultIdempotencyHeader is the request header that carries the
	// idempotency key.
	DefaultIdempotencyHeader = "Idempotency-Key"
	// HeaderIdempotencyReplayed is set to "true" on a replayed response.
	HeaderIdempotencyReplayed = "Idempotency-Replayed"
	// HeaderRetryAfter is set on a 429 with the seconds until a retry may
	// succeed.
	HeaderRetryAfter = "Retry-After"
)
