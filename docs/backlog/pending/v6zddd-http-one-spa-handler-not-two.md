---
title: 'http: one SPA handler, not two'
priority: p2
section: libs
topics:
    - http
---
Two handlers in this workspace serve an embedded SPA and disagree on behaviour:

- `nethttp.SinglePageApp(fsys)` (used by ralvapass and ralvasend): file or `index.html`, no-cache shell, immutable `assets/`, 503 when unbuilt, no compression, no ETag, no API-prefix 404.
- `rest/staticui.New(fsys, opts)` (used by ralvagym, ralvadocket and repuestos): gzip, ETag, CSP and security headers, Cloudflare edge header, revalidated stable names, immutable hashed assets, a real 404 under the API prefix, `ErrNoIndex` for an unbuilt binary.

Keep `staticui` as the one implementation and make the minimal case a thin wrapper (or a documented option), then migrate ralvapass and ralvasend. This also answers ralvapass `k3x8vq` (precompressed assets) and ralvasend `c8z4qm` (compress console assets) for free.

Done when one handler remains and the two consumers use it. Origin: layout and reuse review 2026-12-17.
**2026-12-17: the dependency direction decides it.** `rest/staticui` imports `http/nethttp` (and `rest/problem`), and `rest` requires `nethttp v0.23.1`; `nethttp` cannot import `staticui` without a module cycle. So `SinglePageApp` cannot become a wrapper over `staticui`. The realistic outcomes are: keep both and document that `nethttp.SinglePageApp` is the dependency-light primitive while `staticui` is the API-aware handler (compression, ETag, CSP, edge header, API-prefix 404), or move the primitive into `staticui` as a zero-option mode and deprecate it in `nethttp`. Decide, then the consumer items follow.
**2026-12-17: decided - `staticui` is the one handler.** Its zero-value `Options` already serves the minimal case (shell fallback, no CSP, edge header or compression), so no new mode is needed. `nethttp.SinglePageApp` is deprecated in its doc comment and changelog, and `staticui`'s doc names it as the successor; ralvapass and ralvasend migrate when their checkouts are free.
