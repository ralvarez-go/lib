---
title: Add http/rest/staticui for the embedded SPA
priority: p2
section: libs
---
Three repos serve their embedded SPA with the same rules and three implementations: `ralvagym/internal/webui` (282 lines, gin), `ralvadocket/internal/webui` (499), `repuestos-edge-insiders` webui (364). Each has the `index.html` fallback, `immutable` asset caching, a CSP that permits only `self` (plus inline styles), and the `Cloudflare-CDN-Cache-Control` header that keeps the edge from caching the shell.

Add `http/rest/staticui`: `Handler(fsys fs.FS, Options) http.Handler`, with `Options{Index, CSP, Immutable, EdgeCacheHeader}`. The consumer mounts it under gin or `net/http`; no framework dependency in the module.

Exit: the three copies deleted; one CSP and one cache policy in the estate. Related: repuestos-edge-insiders qkgj89.
