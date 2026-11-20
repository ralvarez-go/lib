---
title: Ship a LICENSE with every module
priority: p2
section: libs
---
MIT lives only at the repository root and no module directory has a `LICENSE`. A Go module zip
contains only the files under the module directory, so `go.ralva.dev/lib/term@v0.68.0` is delivered
with no license text — correct for this workspace, wrong for anyone vendoring or mirroring it.

### Gate
- A `LICENSE` in every module directory (24 today), or a task that copies and verifies them.
- The check runs in `task check`.

### Landed 2026-11-20 (uncommitted)
- `LICENSE` copied into all 24 module directories. A module zip contains only files under the module
  directory, so before this the published module carried no licence text at all.
- Still open: a `task check` step that fails when a module directory has no `LICENSE`, so a new
  module cannot join without one.

Source: `/tmp/opencode/hygiene-report-2026-11-20.md` §F9.
