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

### Ready to run

`scripts/rewrite-consumers.sh` does the mechanical part: dry run by default, `--apply` writes, and it
aliases ours as `<name>lib` when the new name is taken in a file (`ginlib`, `mcpserverlib`). A dry run
over the twelve consumers reports **462 files in 10 app repositories + 75 in identity and notifier**.

Run it **after** the modules are published (`hc259t`), then per repository:
`go get <printed paths>@latest && go mod tidy && task lint test`.

### Progress, 2026-11-13

**Six adopted, committed and green** (`build: adopt go.ralva.dev/lib` in each):

| Repository | Packages tested | Note |
|---|---|---|
| `autobacklog` | 4 | |
| `autoreports` | 16 | |
| `ralvaskills` | 16 | |
| `ralvadocket` | 8 | |
| `ralvasend` | 15 | ours aliased `natslib` where `nats.go` is also imported |
| `repuestos-edge-insiders` | 18 | 35 old imports; not blocked after all — it never touches the clashing types |

`ralvafi/shell` builds too, but it lives inside the `ralvafi` repository and waits for that commit.

**Three remain, all blocked by `4yha4d`**: `ralvafi`, `ralvagym`, `ralvapass` — the published
`identitygin`/`identityclient`/`notifierclient` give them a second `problem.Problem` and
`email.Address`. `ralvafi` and `ralvagym` also need the pgx 5.11 hold (`4tw613`).

**Untouched on purpose**: `ralvapass.rename`, `ralvasend.rename`, `ralvadocket.wt/*`.

Nothing is pushed; each repository's commit is local and only `*.go`, `go.mod` and `go.sum` were
staged, so every other session's work is still uncommitted.

### Progress, 2026-11-13 (later)

Nine of eleven are on `lib` and building: the six from before, plus `identity`, `notifier`, `ralvagym`
and `repuestos-edge-insiders` (the last re-run after the four client mappings existed — it had been
adopted while still requiring `identityclient v0.18.0` and `identitygin v0.10.0`).

Two remain, both tidy-level:

- **`ralvafi`** — its code is clean; one missing `go.sum` entry, so `go mod tidy` never finished.
- **`ralvapass`** — six `// indirect` requires still name retired modules (`corekit`, `email`, `outbox`,
  `pgkit`), and a graph edge still imports `go.ralva.dev/email`, which is what produces the
  `lib/email.Address` clash. Dropping the indirects and re-tidying is the first thing to try.

No `replace` and no `go.work` in any consumer: the workspace in `lib` is the only one, `use` only.
