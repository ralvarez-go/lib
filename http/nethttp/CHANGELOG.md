# Changelog
All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.1] - 2026-11-13

- No functional changes.

## [0.1.0] - 2026-11-13

### Added
- The module is new: the net/http adapter for `rest` — RFC 9457 problem responses, the request-id
  middleware and panic recovery — split out of `rest` so a service without a router framework can
  depend on it alone. Module path `go.ralva.dev/lib/http/nethttp`.
