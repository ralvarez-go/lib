---
title: Cut the releases the 13 untagged modules are owed
priority: p1
section: libs
related:
    - lib#w8h3kq
    - lib#r4t8vn
---
`task status:untagged` (added with `r4t8vn`) lists 13 modules whose own files changed after their
latest tag and were never released:

| module | tag | files |
| --- | --- | --- |
| `conv` | v0.7.0 | 3 |
| `email` | v0.9.0 | 2 |
| `errkind` | v0.7.0 | 3 |
| `http/nethttp` | v0.2.0 | 2 |
| `mcpserver` | v0.14.0 | 2 |
| `nats` | v0.7.1 | 3 |
| `outbox` | v0.6.1 | 3 |
| `resilience` | v0.5.0 | 3 |
| `rpc/connectrpc` | v0.5.1 | 2 |
| `rpc/grpc` | v0.11.1 | 2 |
| `secrets` | v0.1.0 | 3 |
| `tick` | v0.4.0 | 4 |
| `wails` | v0.4.1 | 1 |

The changes are the LICENSE and runnable Example additions (`rf81h3`, `43ak56`) and the 2026-11-21
dependency commits. None carried a CHANGELOG entry, so `release:check` stayed green and the published
module zips are missing their LICENSE and example — and consumers resolve the older `go.mod`.

The four grandfathered tags (`conv`, `errkind`, `resilience`, `tick`) are among them: their tags name
commits that do not touch the module. Cut a new patch tag from a commit that does; never move the
published one.

`term` joins the window for the slice-2 refactor (`w8h3kq`), which has an `[Unreleased]` entry.

Gate: one release commit with an entry per module, one patch tag per module cut from that commit
(`task tag` accepts N tags from one commit), then the consumer window. `task status:untagged` must
then print nothing.
