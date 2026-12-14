---
title: 'mcphttp: add OAuth 2.1 resource metadata (RFC 9728), aud/resource check, and read-only route support'
priority: p1
section: libs
topics:
    - mcp
    - oauth
related:
    - ralvapass#6pwkvk
    - ralvagym#c4mh3p
    - ralvafi#zbkeqv
    - ralvadocket#k8mpqz
---
Reusable OAuth 2.1 Resource Server plumbing in `mcpserver/mcphttp` so `ralvagym`, `ralvafi`, and `ralvadocket` share one implementation instead of re-implementing RFC 9728 / RFC 8707 / `WWW-Authenticate` per repo.

Scope:
- Add optional Protected Resource Metadata config to `mcphttp.Config` and serve `/.well-known/oauth-protected-resource` (RFC 9728, unauthenticated alongside `HealthPath`, behind `Before` host guards if configured) advertising `authorization_servers` (`ralvapass`) and `resource`.
- Provide an auth/challenge helper (or `auth` integration) that emits `WWW-Authenticate: Bearer resource_metadata="..."` on `401` and enforces RFC 8707 `aud` / `resource` claim matching against the server's canonical URI.
- Support mounting an optional read-only MCP handler (e.g. `ReadOnlyPath` `/mcp/readonly` or `ReadOnlyMCP`) cleanly on the same mux/server lifecycle.
- Keep `2025-11-25` handshake compatibility verified for Gemini Connected Apps alongside `2026-07-28`.

Done when `mcphttp.Handler` tests cover RFC 9728 metadata, 401 `resource_metadata` challenges, `aud` mismatch rejection, and optional `/mcp/readonly` routing, and the change is tagged for consumer apps.

Progress (2026-12-14):
- Implemented in `mcpserver/mcphttp/mcphttp.go` (`ProtectedResource`, `ProtectedResourcePath`, `ReadOnlyMCP`, `ReadOnlyPath`, `ReadOnlyAuth`, `BearerAuth` / `BearerAuthConfig`) and `mcpserver/auth.go` (`RequireResourceAudience`, `AudienceExtraKey`), plus `CHANGELOG.md`.
- Verified: `golangci-lint`, doccheck, govet fieldalignment, and `go test -race` (76 passed in 5 packages).
- Remaining: commit and tag `mcpserver/v0.x.x` (once ready to release) so consumer apps (`ralvagym#c4mh3p`, `ralvafi#zbkeqv`, `ralvadocket#k8mpqz`) can pin it.
