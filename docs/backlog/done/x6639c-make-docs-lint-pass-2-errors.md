---
title: Make docs_lint pass (2 errors)
priority: p3
section: tooling
---
## Why
`docs_lint.py docs` reports 2 errors and 1 warnings as of 2026-12-29, so the repository's docs gate cannot pass clean; examples:
- `ERROR designs/2026-11-21-term-format-split.md: related path not found: ../backlog/archive/gj2p0h-split-term-into-a-formatting-module-and-an-interactive-one.md`
- `ERROR designs/2026-11-21-term-format-split.md: status 'accepted' not in ['active', 'done', 'draft', 'obsolete']`

## Work
Fix the broken links/frontmatter/related paths (or point cross-repo links at the new module paths), keeping warnings from growing; do not rewrite accepted ADR bodies or review bodies.

## Done when
`python3 ~/.config/opencode/skills/docs-architect/scripts/docs_lint.py docs` exits 0 with 0 errors; warnings are not new.

## Resolution (2026-12-31)
- `docs/designs/2026-11-21-term-format-split.md`: `status: accepted` -> `done`, and `related` path made relative to `docs/` (`backlog/archive/...`).
- `docs_lint.py docs` now reports 0 errors, 1 pre-existing orphan warning (`plans/2026-11-13-estate-surfaces-plan.md`).
