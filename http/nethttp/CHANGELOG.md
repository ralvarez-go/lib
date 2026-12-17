# Changelog
All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]
### Deprecated
- `SinglePageApp`: use `go.ralva.dev/lib/http/rest/staticui`, the one SPA handler; this
  primitive stays for callers that cannot import the rest module.

## [0.3.0] - 2026-12-15

### Added
- `ConsoleConfigPath` and `ConsoleConfigHandler`: the `/console-config.json` runtime settings endpoint
  shared by the operator consoles (environment label from `prod`/`production`, `staging`,
  `dev`/`development`, GET/HEAD only).

## [0.2.1] - 2026-11-21
### Changed
- `go.ralva.dev/lib/http/rest` v0.21.2 (was v0.21.1).

## [0.2.0] - 2026-11-21

### Added
- `Server`, `ServerConfig` and `NewServer`: the house bootstrap for a net/http service. It serves
  `GET /healthz`, and `GET /readyz` and `GET /metrics` when configured, wraps a caller-owned mux (or
  an application handler mounted at `/`) in `RequestID` and `Recovery`, applies the lifecycle default
  I/O timeouts, and shuts down gracefully through `Serve(ctx)`.

## [0.1.1] - 2026-11-13

- No functional changes.

## [0.1.0] - 2026-11-13

### Added
- The module is new: the net/http adapter for `rest` — RFC 9457 problem responses, the request-id
  middleware and panic recovery — split out of `rest` so a service without a router framework can
  depend on it alone. Module path `go.ralva.dev/lib/http/nethttp`.
