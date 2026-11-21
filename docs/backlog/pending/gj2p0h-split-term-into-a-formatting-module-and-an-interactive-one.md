---
title: Split term into a formatting module and an interactive one
priority: p3
section: libs
---
`term` is a framework sold as one library: 13 packages, 8,114 LOC, 15 direct dependencies,
99 functions and 142 methods — the largest public surface in the estate by 3x. A consumer that wants
`WriteTable` compiles cobra, bubbletea, huh, glamour, ntcharts and viper.

The root package is cobra-coupled (`Confirm`, `IsDestructive`, `MarkDestructive` take
`*cobra.Command`) and owns mutable package state:

- `term/status.go:42` `var statusKeywords = map[string]Status{}`, mutated by `RegisterStatus`
- `term/cli/output.go:70` `var BaseFormats = []output.OutputFormat{...}`, exported and mutable
- `term.Themes()` returns a map by value, so callers mutate shared themes

Size signal: `term/session/session.go` 1,390 lines, `term/form/form.go` 1,073;
`New` at `term/session/session.go:272` is 97 lines, the only function over 90 in the estate.

6 repositories use it, so it is load-bearing — but it is the module most likely to be copied
instead of imported.

### Gate
- A split along the existing seam: `term/table` + `term/output` (pure formatting, stdlib+lipgloss
  only) and `term/session` + `term/form` (interactive), with `term` keeping the cobra facade.
- Each resulting module imports only what its own capability needs.

Source: `/tmp/opencode/hygiene-report-2026-11-20.md` §F5.

### Slice 1, 2026-11-21: `term/format` exists, root re-exports
Design: [`docs/designs/2026-11-21-term-format-split.md`](../../designs/2026-11-21-term-format-split.md).

- Moved into `term/format`: `table.go`, `text.go`, `align.go`, `theme.go`, `banner.go`, `status.go`,
  `capability.go`, `marks.go` and their tests, plus `StripANSI` (it lives in the comparator's file
  now).
- The root keeps the same API as type aliases and forwarding vars, so this release breaks nobody.
- Proof: `go list -deps ./format` names no cobra, bubbletea, bubbles, huh, glamour, ntcharts or
  viper; lipgloss, `charmbracelet/x/{ansi,term}`, go-pretty and the standard library only.
- Remaining: slice 2 (subpackages import `term/format` for formatting symbols), 3 (module boundary
  only if a second consumer wants it), 4 (drop the shim — breaking, minor bump).

### Slice 2, 2026-11-21: the subpackages use `term/format`
- Every subpackage reaches the formatting symbols through `term/format` (aliased `termformat`), not
  the root.
- Root-free now: `format`, `chart`, `markdown`, `datepicker`, `history`, `prefs`.
  `go list -deps` for each names no cobra, bubbletea, huh or viper — except `chart`, whose ntcharts
  dependency pulls bubbletea by itself.
- Still importing the root, for interactive types they use: `cli` (flag helpers), `form`/`huh`/
  `settings` (`KeyMap`), `session` (`Result`, `Capture`, `Progress`), `output` (`Capture`, `Data`,
  `Panel`, `RowAction`).
- Next: the result model (`Result`, `Data`, `Panel`, `Capture`, `RowAction`) is what keeps `output`
  on the root; moving it into `term/result` is the real prerequisite for slice 3, not the module
  boundary itself.

### Slice 3, 2026-11-21: the result model gets its own package
- `term/result` holds `Result`, `Capture`, `Data`, `Panel`, `RowAction`, `RowActionMsg` and the
  `Capture` methods; `capture_test.go` moved with it. Standard library only.
- The root aliases them, so `term.Capture` and friends are unchanged for consumers.
- `term/output` now imports `term/result` and `term/format` and no longer imports the root; its
  bubbletea comes from `term/chart` → `ntcharts`, not from the root.
- The module boundary (slice 4's prerequisite) is now a publishing decision, not a code one:
  `format` and `result` both compile alone. What is left of the root is cobra + bubbletea, which is
  what a formatting-only consumer should not compile.
