---
title: Make an untagged module change visible
priority: p2
section: tooling
---
`task release:check` compares the first numbered heading in a module's CHANGELOG to its latest tag, so
an `## [Unreleased]` block is invisible to it. A module whose code moved after its tag, with no entry
and no release, passes the gate and reads as released.

That is not hypothetical. On 2026-11-21 seven `chore(deps)` commits (`0642132` … `ce2a6e7`) changed
23 modules' `go.mod`/`go.sum`, none of them carried a CHANGELOG entry, and `task check` stayed green.
The gap was found by hand — a per-module `git diff --quiet <tag> HEAD -- <dir>` loop — and closed
with `273d6dc` plus eight patch tags. The next one will be found the same way, which is the defect.

### Proposal
A `task status:untagged` that lists, for every module, whether its own files changed since its latest
tag: `dir`, latest tag, changed file count, and whether the CHANGELOG has anything between
`## [Unreleased]` and the tag. Advisory like `task deadcode` — run before a release window, not part
of `task check`, because an unreleased change is the normal state between releases.

Details it has to get right:
- Only the module's own files: `config` must not inherit `config/viper`'s changes, and `db/postgres`
  must not inherit `db/postgres/pgtest`'s. The simple `git diff <tag> HEAD -- <dir>` loop counts the
  nested module and is why the first pass on 2026-11-21 reported 23 modules instead of the 8 that
  actually had dependency changes.
- Tag selection by exact prefix `"<dir>/v[0-9]*"` and a numeric version sort, so
  `ratelimit/valkeytest/v0.1.0` never stands in for `ratelimit/v0.10.0`.
- Exit 0 either way unless `--strict` is passed; a release window ends when it prints nothing.

### Gate
- On the tree after a release window it prints nothing.
- Given a module whose `go.mod` changed after its tag, it names that module and the tag.
- It does not name a module that only inherited a nested module's change.
