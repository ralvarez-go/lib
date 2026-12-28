---
slug: lib
name: lib
sections:
- libs
- consumers
- tooling
- diagrams
---

# lib backlog

The workspace's queue: only what is **open**. The design that produced this repository is
[`docs/designs/2026-11-13-library-consolidation.md`](../designs/2026-11-13-library-consolidation.md);
the hand-off prompt is [`docs/plans/2026-11-13-continuation-prompt-lib-consolidation.md`](../plans/2026-11-13-continuation-prompt-lib-consolidation.md).

Sections: **libs** is module work (names, code, lint), **consumers** is the rewrite of the
repositories that import these modules, **tooling** is the vanity host, tags, CI and release
machinery.

A row states its own gate; when it needs a decision, ask instead of guessing. Closing an item:
`rbg done <id>`. Review it monthly, and delete what has gone stale rather than archiving it.
