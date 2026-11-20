---
title: Decide whether stylecheck and governance belong in lib
priority: p2
section: libs
---
The two repository-tooling modules are still out, by design (migration step 7). By the time the
rest is settled, ask whether a tool belongs in a workspace that also holds `db/postgres`:
`go.ralva.dev/repokit/cmd/diagrams` is consumed through a `tool` directive, and the style gate runs
inside each repository's own test suite. Staying standalone is a valid answer.

If they move: `stylekit` -> `stylecheck`, `repokit` -> `governance` (or `repo`), and the
2026-11-13 style-gates plan in ralvafi needs the new names in the same change.

Gate: a decision recorded, either in the design's step 7 or in the plan that owns the two kits.

### Recommendation 2026-11-20
Stay standalone. `lib` is Go plumbing with 24 published modules and 11 consumers; `stylecheck` and
`governance` are repository tooling, consumed through a `tool` directive and a per-repository test
gate, and they share no dependency with anything here. Moving them would put a linter's vendor tree
in every consumer's module graph for a capability no consumer imports at runtime.
Record the answer in the design's step 7; no code moves.

### Decided 2026-11-20
Stay standalone. No code moves; the answer belongs in the design's step 7.
