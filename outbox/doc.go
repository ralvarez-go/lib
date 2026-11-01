// Package outbox is a transactional outbox kit: facts are appended in the
// caller's transaction and published at least once, in order per aggregate.
//
// The root package holds ports and logic only and imports nothing outside the
// standard library. Adapters live in sibling packages. See
// docs/designs/2026-10-31-outbox-and-notifier-libraries.md in the identity
// repository for the design.
package outbox
