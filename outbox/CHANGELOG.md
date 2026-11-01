# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Module skeleton and tooling.
- `Backoff`: exponential delay with equal jitter, capped.
- `Permanent`, `IsPermanent` and `ErrNotInTx`.
- `Event`, `NewEvent` (UUID v7), `Backlog`, `ParkedEvent` and the ports `Store`, `Writer`, `Sink` and `Transactor`.
- `Relay` with `Pass` and `Run`: at-least-once publishing, ordered per aggregate, parking after `ParkAfter` permanent failures, pruning; `Run` is driven by `tick`.
- `memory` adapter: also transactional (appends commit or roll back with `WithinTx`).
- `storetest` conformance suite.
- `postgres` adapter with an embedded migration (`outbox_events`) and a concurrent-claim test.
