// Package ginkit is the gin glue for restkit: response helpers that write the
// restkit envelope, problem+json and conditional-request helpers, request
// validator registration, and the middleware a gin service would otherwise copy
// (request id, logger, recovery, CORS, body limit, security headers, gzip,
// idempotency, rate limit) plus health/readiness handlers.
package ginkit
