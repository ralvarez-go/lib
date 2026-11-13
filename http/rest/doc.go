// Package restkit holds the framework-free pieces of the house REST
// conventions: the response envelope, the list metadata, and the opaque
// keyset-cursor codec. It imports only the standard library, so any HTTP
// framework adapter (see ginkit) and any client can share one wire contract.
//
// Subpackages:
//
//   - problem: RFC 9457 problem details (application/problem+json).
//   - client:  a small HTTP client core that decodes both the envelope and
//     problem details into one error type.
//   - httpcache: an http.RoundTripper that caches GET responses with HTTP
//     cache semantics (freshness, ETag revalidation, offline/refresh).
package restkit
