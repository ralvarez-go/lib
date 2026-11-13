---
title: Rewrite the consumer repositories in one window
priority: p1
section: consumers
---
Twelve repositories require a house module; the per-project lists, the `corekit` split order and the
worktrees to skip are in the design's "Consumers to rewrite" section. Do it in one window: a
half-migrated graph is worse than either state.

- `ralvafi` (23 modules, the widest), `ralvafi/shell` (1), `ralvagym` (20), `ralvapass` (17),
  `ralvasend` (13), `repuestos-edge-insiders` (13), `ralvadocket` (8), `autoreports` (5),
  `autobacklog` (5), `ralvaskills` (3), `identity` (7), `notifier` (7).
- Longest path first: `go.ralva.dev/corekit/xconv` -> `go.ralva.dev/lib/conv` before
  `go.ralva.dev/corekit` -> `go.ralva.dev/lib/errkind`, or the root rule swallows the subpackage.
- Skip `ralvapass.rename`, `ralvasend.rename` and the `ralvadocket.wt/*` worktrees.

Gate: `task lint test` green in every rewritten repository.
