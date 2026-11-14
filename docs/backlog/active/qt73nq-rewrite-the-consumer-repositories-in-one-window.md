---
title: Rewrite the consumer repositories in one window
priority: p1
section: consumers
blocked_by:
    - 4yha4d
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

### Ready to run

`scripts/rewrite-consumers.sh` does the mechanical part: dry run by default, `--apply` writes, and it
aliases ours as `<name>lib` when the new name is taken in a file (`ginlib`, `mcpserverlib`). A dry run
over the twelve consumers reports **462 files in 10 app repositories + 75 in identity and notifier**.

Run it **after** the modules are published (`hc259t`), then per repository:
`go get <printed paths>@latest && go mod tidy && task lint test`.
