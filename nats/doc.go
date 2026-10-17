// Package natskit is the shared NATS JetStream plumbing for services that use
// the broker to distribute work and publish events while their database stays
// the authority.
//
// It owns the generic parts: a connection whose password comes from a file,
// idempotent stream and consumer setup, a publisher that sets the dedupe
// message id, a bounded pull-consume loop with an explicit disposition for
// each message, a drain-aware worker runner, max-delivery advisories and
// Prometheus instruments. It knows nothing about any service's subjects,
// payloads or database.
package natskit
