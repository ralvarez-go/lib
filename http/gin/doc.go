// Package ginkit is the gin glue for restkit: response helpers that write the
// restkit envelope, problem+json and conditional-request helpers, request
// validator registration, and the middleware a gin service would otherwise copy
// plus health/readiness handlers.
//
// The root holds the response vocabulary and the small always-on middleware
// (request id, logger, recovery, body limit, bearer auth). Middleware that owns
// a config type or a dependency lives in a subpackage: cors, gzip, ratelimit,
// idempotency, secureheaders and etag (NotModified, IfMatch).
package ginkit
