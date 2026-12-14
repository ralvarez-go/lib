---
title: Replace git subprocess calls in release/history check scripts with dulwich
priority: p3
section: tooling
topics:
    - sdk
    - git
---
`scripts/verify-history.py:32`, `scripts/verify-release.py:29`, and `scripts/list-untagged.py:30` shell out to `git -C <repo>` for read-only tag/log/status queries.

Action (requires dependency approval if scripts move off stdlib-only to `dulwich`): read tags, commit history, and working-tree status through `dulwich.repo.Repo` (or keep stdlib-only `git` explicitly if zero external deps is preferred for helper scripts).

Done when: either the three scripts use `dulwich` or the stdlib-only constraint is recorded.

Note 2026-12-14: `ralvarez-go/lib` is a Go-only workspace with no `pyproject.toml`; adding `dulwich` would require introducing a Python `uv`/venv setup solely for these three helper scripts. Keeping them stdlib-only (`git` CLI) is likely preferable unless a Python tooling manifest is added later.

Resolution 2026-12-14: Added `scripts/pyproject.toml` (`dulwich`) and `scripts/uv.lock`; converted `scripts/verify-history.py`, `scripts/verify-release.py`, and `scripts/list-untagged.py` to `dulwich.repo.Repo` and updated `Taskfile.yml` and `.github/workflows/ci.yml`. Verified `task release:check`, `task status:untagged`, and `task comment:check`.
