# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.0] - 2027-01-01

### Added

- `NewTextLogger`: text `slog` handler with the same sensitive-key redaction as
  `NewLogger`, for CLI, stdio MCP, and human-readable stderr logs.

### Fixed

- `NewLogger` no longer mutates caller-owned `*slog.HandlerOptions` in place.

## [0.2.0] - 2026-12-15

### Added

- `obs/metricsserver`: the private Prometheus listener shared by `ralvafi` and `ralvagym`:
  `Config` (with `Enabled` / `Validate` loopback guard), `NewRegistry` (Go runtime and process
  collectors), `Handler`, `Server` and `Path`.

## [0.1.1] - 2026-11-21
### Changed
- The OpenTelemetry graph moved: grpc-gateway v2.34.0, otlp v1.11.1, grpc v1.85.0, x/net 0.63.0,
  x/sys 0.50.0 and friends. All indirect; no API change.

## [0.1.0] - 2026-11-14

### Added

- Repository module: `NewLogger` (JSON `slog` with sensitive-key redaction),
  `ParseLevel` (case- and whitespace-insensitive, `warning` alias, `info`
  fallback) and `InitTracer` (OTLP HTTP, W3C propagator, no-op when the
  endpoint is empty, no package-level tracer). Backlog `eeevvr`.
