# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [0.19.0] - 2026-12-20

### Added
- Batch helpers: `ItemResult[T]` and `BatchResult[T]` envelopes, `RunBatch`,
  `CheckForms`, `UnionInputSchema` for one-item-or-`items` tool inputs, and
  `NotifyProgress` for long-running calls.

## [0.18.0] - 2026-12-16

### Added
- `Config.Title` on `mcpserver.Config`, `ToolListCacheable` for raw SDK servers
  that want the shared five-minute public tools/list cache hint, and
  `mcphttp.ApplyEdge` / `mcphttp.VerifiedUser` / `mcphttp.EdgeConfig` for the
  shared HostGuard, cross-origin, per-address and optional per-caller rate-limit
  edge chain.

## [0.17.0] - 2026-12-16

### Added
- `ReadOnlyAnnotations` and `WriteAnnotations`, so MCP servers stop writing
  the same explicit `mcp.ToolAnnotations` constructors around every tool.
- `StaticTokenVerifier`, a constant-time single-token verifier with optional
  RFC 8707 resource audience metadata, shared by local and single-caller MCP
  servers.

## [0.16.1] - 2026-12-15

### Changed
- `clientconfig` writes MCP client configuration through `go.ralva.dev/lib/fileio.WriteFileAtomic`
  instead of overwriting the JSON file directly, so a crash cannot leave a truncated config; the
  module now requires `fileio` v0.2.0.

## [0.16.0] - 2026-12-15

### Added
- `mcpserver`: `IsJWT`, `PopulateJWTClaims` and `AudienceVerifier`, so MCP servers sharing backend
  personal access tokens and OAuth 2.1 JWTs stop copying the claim decoder and RFC 8707 audience
  wrapper. `PopulateJWTClaims` decodes aud, exp and scope directly, since ML-DSA-65 is not registered
  with golang-jwt.
- `mcphttp`: `ResourceMetadataURL`, the RFC 9728 metadata URL for a resource (origin plus the
  protected-resource path and the resource's own path).

## [0.15.0] - 2026-12-14

### Added
- `mcphttp`: `ProtectedResource` / `ProtectedResourcePath` on `Config` to serve RFC 9728 OAuth Protected Resource Metadata (`/.well-known/oauth-protected-resource` and suffixed MCP paths) unauthenticated behind `Before`, `ReadOnlyMCP` / `ReadOnlyPath` / `ReadOnlyAuth` to mount an optional read-only endpoint (`/mcp/readonly`), and `BearerAuth` / `BearerAuthConfig` for `WWW-Authenticate` `resource_metadata` challenges.
- `mcpserver`: `RequireResourceAudience` and `AudienceExtraKey` for RFC 8707 / `oauthex.MatchesResource` audience validation.

## [0.14.1] - 2026-11-21
### Changed
- `go.ralva.dev/lib/lifecycle` v0.6.1 (was v0.6.0) and `go.ralva.dev/lib/ratelimit` v0.10.0
  (was v0.9.0).

## [0.14.0] - 2026-11-21
### Changed
- **Breaking:** `mcpserver/http` is now `mcpserver/mcphttp` (package `mcphttp`). Named `http`, every
  importer had to alias it — the consumers this module was extracted from wrote `httplib` — for the
  same reason `http/nethttp` repeats its parent instead of shadowing the standard library.
- **Breaking:** `mcpserver/config` is now `mcpserver/clientconfig` (package `clientconfig`), so a
  program importing both it and `go.ralva.dev/lib/config` no longer has two packages named `config`.
  The package has always written the *client's* config; the name now says so.

## [0.13.0] - 2026-11-13

### Changed
- **Breaking:** the module path is `go.ralva.dev/lib/mcpserver` (was `go.ralva.dev/mcpkit`);
  every import changes.
- `mcpserver/config` is folded into this module: one module per capability, so the installer and
  the server it configures ship together.

## [0.12.0] - 2026-11-07

### Added
- **`mcpconfig`**: a package that writes an MCP server into the project config the clients read — `.mcp.json` (Claude Code, `mcpServers`) and `opencode.json` (OpenCode, `mcp.servers`). One `Server` carries a command (local, stdio) or a URL (remote, streamable HTTP); the package spells each client's shape, preserves the servers and keys already in the file, and leaves a file that already holds the entry untouched. It accepts the flat `mcp.<name>` shape OpenCode still reads and rewrites it nested, as `opencode mcp add` does.

### Changed
- **Breaking:** the module path is `go.ralva.dev/mcpkit` (was `go.ralvarez.dev/mcpkit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- `httpguard.RateLimit` wraps its limiter with `ratelimit.FailOpen` instead of handling the limiter error inline; the behavior and the log line are the same. Needs the ratelimit release that adds `FailOpen`.
- The backlog is one file per item now: `docs/backlog/project.md` plus one file per item under `pending/`, `active/`, `done/` and `archive/`, with the item id in the filename. `docs-architect` 1.1.0 documents both layouts (this one and the list). Documentation only: no runtime change.

## [0.10.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/mcpkit` (was `github.com/ralvarezdev/mcpkit`); every import changes. Minor bump.

## [0.9.0] - 2026-10-13

### Added

- Add mcpserver, a builder for schema-driven MCP tools

## [0.8.1] - 2026-10-13

### Changed

- Require ratelimit v0.5.2 and svckit v0.3.0

## [0.8.0] - 2026-10-12

### Added

- Add mcpapp helpers for MCP Apps

### Changed

- `mcpapp`: Type the visibility enum and split by feature

## [0.7.0] - 2026-10-11

### Added

- `mcphttp`: Add the serve skeleton for an MCP server

### Changed

- Require svckit v0.2.0 for Probe

## [0.6.0] - 2026-10-11

### Added

- Add agent-safe tool errors and an `httpguard` subpackage

## [0.5.0] - 2026-10-02

### Added

- Add ErrorMsg.ToolError to sanitize tool handler errors

## [0.4.1] - 2026-09-30

### Changed

- Require Go 1.27.1

## [0.4.0] - 2026-09-30

### Added

- Add RecoverWith slog middleware and Callers.Delete

## [0.3.0] - 2026-09-30

### Changed

- Drop the unadopted tool-output and API-key helpers

## [0.2.0] - 2026-09-29

### Added

- `auth`: Add BearerToken and RequireAPIKey
- `tools`: Add ErrorMsg and the tool result helpers

## [0.1.0] - 2026-09-29

### Added

- Add RecoverMiddleware, BackendVerifier, CallerToken and Callers

[Unreleased]: https://github.com/ralvarezdev/mcpkit/compare/v0.9.0...HEAD
[0.1.0]: https://github.com/ralvarezdev/mcpkit/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/mcpkit/compare/v0.1.0...v0.2.0
[0.3.0]: https://github.com/ralvarezdev/mcpkit/compare/v0.2.0...v0.3.0
[0.4.0]: https://github.com/ralvarezdev/mcpkit/compare/v0.3.0...v0.4.0
[0.4.1]: https://github.com/ralvarezdev/mcpkit/compare/v0.4.0...v0.4.1
[0.5.0]: https://github.com/ralvarezdev/mcpkit/compare/v0.4.1...v0.5.0
[0.6.0]: https://github.com/ralvarezdev/mcpkit/compare/v0.5.0...v0.6.0
[0.7.0]: https://github.com/ralvarezdev/mcpkit/compare/v0.6.0...v0.7.0
[0.8.0]: https://github.com/ralvarezdev/mcpkit/compare/v0.7.0...v0.8.0
[0.8.1]: https://github.com/ralvarezdev/mcpkit/compare/v0.8.0...v0.8.1
[0.9.0]: https://github.com/ralvarezdev/mcpkit/compare/v0.8.1...v0.9.0
