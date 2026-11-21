---
title: Add http/rest/staticui for the embedded SPA
priority: p2
section: libs
---
Three repos serve their embedded SPA with the same rules and three implementations: `ralvagym/internal/webui` (282 lines, gin), `ralvadocket/internal/webui` (499), `repuestos-edge-insiders` webui (364). Each has the `index.html` fallback, `immutable` asset caching, a CSP that permits only `self` (plus inline styles), and the `Cloudflare-CDN-Cache-Control` header that keeps the edge from caching the shell.

Add `http/rest/staticui`: `Handler(fsys fs.FS, Options) http.Handler`, with `Options{Index, CSP, Immutable, EdgeCacheHeader}`. The consumer mounts it under gin or `net/http`; no framework dependency in the module.

Exit: the three copies deleted; one CSP and one cache policy in the estate. Related: repuestos-edge-insiders qkgj89.

### Progress 2026-11-21
`http/rest` v0.22.0 ships `staticui`: `New(fs.FS, Options)` with the SPA fallback, immutable hashed
assets, revalidated stable files, the API-prefix 404, CSP and security headers, the Cloudflare edge
header, the shell cookie, start-up gzip and ETags (`304` on a conditional request). `ErrNoIndex` lets
a caller serve the API alone.

`ralvagym` migrated (`c5b2aec`, lint `52a7000`): `internal/webui` is now a 60-line wrapper, and a
build without a shell still 404s. Remaining: `ralvadocket` (session cookie + `ErrNoBuild`) and
`repuestos-edge-insiders` (precompression + the 503 page); both features exist in the module.

### Closed 2026-11-21
`http/rest` v0.22.0 shipped `staticui`; v0.23.0 made a non-read method a `405` with `Allow: GET, HEAD`
and refreshed the shell cookie on a `304`; v0.23.1 stopped presetting `Content-Length` on a `GET` so a
gzip middleware in front can label the body it writes.

All three consumers migrated and their suites pass: `ralvagym` (`c5b2aec`), `ralvadocket` (`67af49a`)
and `repuestos-edge-insiders` (`cce437a`). The not-built cases (gym's 404-only dashboard, docket's
`ErrNoBuild`, repuestos' 503 page) stay with their apps.
