// Package obs holds the house observability primitives: a JSON logger with
// sensitive-key redaction, the log-level parser every binary shares, and the
// OpenTelemetry tracer setup.
//
// It is generic by design. Nothing here knows about a tenant, an asset or any
// other domain term; domain metrics and spans stay in the service.
package obs
