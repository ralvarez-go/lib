---
title: Write http/nethttp's README and CHANGELOG
priority: p1
section: libs
---
`http/nethttp` is the only module with no `README.md` and no `CHANGELOG.md`, and 8 repositories
require it. It is also a dependency of `http/gin`, so the whole estate reaches it transitively.
23 commits touched it in the last 90 days — fourth most active — and it is at v0.1.1.

`http/nethttp/doc.go` is good, so the gap is the consumer-facing page only: what the middleware
does, the request-id context key, and the RFC 9457 response shape.

### Gate
- A README in the shape of the sibling modules (`http/rest`, `http/gin`).
- A CHANGELOG with version headings covering v0.1.0 and v0.1.1.

### Landed 2026-11-20 (uncommitted)
- `README.md` written: problems, recovery, request ids, health/readiness, auth, headers and SPA, a
  mount-order example, and the readiness body shape.
- `CHANGELOG.md` created with `0.1.0` (the split out of `rest`) and `0.1.1` (no functional changes).
- Every claim checked against `health.go`, `requestid.go` and `recover.go`: the readiness checks run
  in name order, each under its own timeout, and answer the probe's own
  `{"status","failed"}` body — not a problem detail.

Source: `/tmp/opencode/hygiene-report-2026-11-20.md` §F4.
