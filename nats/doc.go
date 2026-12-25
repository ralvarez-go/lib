// Package nats is the shared NATS JetStream plumbing for services that use
// the broker to distribute work and publish events while their database stays
// the authority.
//
// It owns the generic parts: a connection whose password comes from a file,
// idempotent stream and consumer setup, a publisher that sets the dedupe
// message id (plus protobuf headers and marshaling helpers), validated
// subject-token helpers for multi-tenant/per-app routing, a bounded
// pull-consume loop with an explicit disposition for each message, a
// drain-aware worker runner, max-delivery advisories and Prometheus
// instruments. It knows nothing about any service's concrete subjects,
// payloads or database.
package nats
