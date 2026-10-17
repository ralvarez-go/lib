# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.2.1] - 2026-10-17

### Changed

- The singleton metrics are labeled `task`, not `job`: `job` is Prometheus' own target label and a scrape
  would have renamed it to `exported_job`. No release has been deployed with the old label.

## [0.2.0] - 2026-10-17

### Added

- `EnsureLockBucket` and `RunSingleton`: run a job on one replica at a time with a lease in a JetStream
  key-value bucket (create to acquire, compare-and-set to renew every third, delete to release; the job's
  context is canceled when the lease is lost).
- Metrics `<ns>_nats_singleton_leader` and `<ns>_nats_singleton_lease_lost_total`.

## [0.1.0] - 2026-10-17

### Added

- `Dial`, `Client`, `Config`: an authenticated connection with the password read from a file.
- `EnsureStream`, `EnsureConsumer`, `Pending`: idempotent setup and backlog gauges.
- `Publish`: dedupe message id, bounded wait for the server's acknowledgement.
- `Consume` with `Handler` and `Disposition` (`Ack`, `Nak`, `Term`, `Leave`): a bounded pull loop that
  reopens a failed iterator.
- `Run`: workers with a drain timeout; handler context outlives shutdown.
- `WatchMaxDeliver`: max-delivery advisories.
- `NewMetrics`: `<namespace>_nats_*` instruments.
