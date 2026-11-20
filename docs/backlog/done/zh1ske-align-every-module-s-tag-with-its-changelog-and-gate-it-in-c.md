---
title: Align every module's tag with its CHANGELOG and gate it in CI
priority: p1
section: libs
---
A consumer pinned at `v0.3.0` cannot tell what `v0.4.0` changed. Three defects, all consumer-facing.

### 1. Tags do not name the module's code
27 of 30 tags name a commit that does not touch their module directory:

```
term/v0.68.0        @ 1b53f27 "docs: record the pgx 5.11 hold and its two follow-ups"
db/postgres/v0.14.1 @ aafdb2e "fix(config): require viper for the viper subpackage"
http/rest/v0.21.1   @ aafdb2e (same commit)
nats/v0.7.0         @ 68c0284 "feat(obs): add the observability primitives"
```

22 tags sit on `1b53f27`, 4 on `aafdb2e`, 3 on `68c0284`, 1 on `5c8a05b`. Checked with
`git diff --quiet <tag>^ <tag> -- <module>` per tag.

### 2. CHANGELOGs stop behind the tag
20 of 24 are stale by one or more versions: `http/rest` tagged v0.21.1, notes at 0.19.0;
`term` v0.68.0 vs 0.67.0; `config` v0.6.0 vs 0.4.0; `nats` v0.7.0 vs 0.5.0.
`conv`, `errkind` and `obs` have only `## Unreleased`. `http/nethttp` has no file.

### 3. It breaks a rule already written down
`AGENTS.md`: "Each module keeps its own `CHANGELOG.md` and its own tag line."

### Gate
- Every tag cut on the commit that changes its module.
- A `task release:check` that fails when the tag commit does not touch the module directory, or when
  the tag version differs from the top `## [x.y.z]` heading.
- CI runs it; the four modules without version headings get their history written back.

Source: `/tmp/opencode/hygiene-report-2026-11-20.md` §F1.

### Landed 2026-11-20 (uncommitted)
- `scripts/verify-release.py`: per module, the latest tag, whether the tag commit touches the module,
  and the CHANGELOG's top heading. `--strict` makes tag placement fatal for every tag (the one-time
  audit); the default gate grandfathers tags cut before 2026-11-20, because a published tag cannot be
  moved.
- **Backfilled 22 modules** (23 entries): every CHANGELOG now carries the version it was tagged at,
  with the consolidation move, the real post-graft changes (`config` 0.6.0 `viper.Load`, `nats` 0.7.0
  `NewKV`, `obs` 0.1.0, `db/postgres` 0.14.1 pgx hold, `http/gin` 0.20.0 page-query removal,
  `mcpserver` 0.13.0 config fold-in, `http/rest` 0.21.x client helpers). `http/nethttp` had no
  CHANGELOG and now has one.
- `task release:check` runs it and is wired into `check` and `ci.yml`.
- `task tag` refuses a tag with no `## [x.y.z]` entry, an uncommitted entry, or a module unchanged
  since its previous tag.
- Remaining, by decision: 22 tags still name a commit that does not touch their module. They are
  published, so re-cutting them would break consumer pinning; the gate grandfathers them and stops
  the next one.
