---
title: Split term into a formatting module and an interactive one
priority: p3
section: libs
resolution: dropped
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

### Dropped 2026-11-21: the packages stay in the `term` module
The gate was "a second consumer outside this repo wants it without the TUI". It is unmet:

- No repository imports `go.ralva.dev/lib/term/format` or `go.ralva.dev/lib/term/result`; grep across
  `~/Dev` finds zero hits outside `lib`. Consumers reach formatting only through the root aliases.
- The three non-interactive consumers do not become format-only consumers either. `ralvagym` calls
  the formatting API and `term/chart.Sparkline`, and `chart` stays in the root module. `ralvadocket`
  and `autobacklog` (both build `rdk`) use `term/output` + `term/cli`, and `output/chart.go` imports
  `term/chart`. All of them would keep requiring the root module after the split.
- What the split would buy is real but unclaimed. A scratch module importing `term/format` and nothing
  else, fresh cache: 75 modules in the build list, 77 MB of module cache, with cobra, bubbletea, huh,
  glamour, ntcharts and viper present because the root's `go.mod` requires them. The same package
  under its own `go.mod`: 33 modules. No consumer sits on the paying side of that 42-module
  difference.

Two modules, two tag lines and a tag-ordering rule for zero changed build lists is the wrong trade
today. The aliases stay as the API — they are no longer a transition to retire.

The seam consumers do sit behind is **render vs interactive**: `format`, `result`, `chart`, `output`
and `markdown` versus `session`, `form`, `huh`, `settings`, `cli`, `datepicker`, `history` and
`prefs`. That cut drops cobra, huh, viper and glamour from a rendering consumer's build list;
bubbletea, ntcharts and asciigraph stay, because `term/chart` renders through them. It needs the
render half as one module plus `output/chart.go` beside `chart` — a new design, not a repackaging of
this one.

Reopen only if a consumer outside this repository imports `term/format` or `term/result` and neither
the root, `term/chart` nor an interactive subpackage. The reasoning and the numbers are in the
design's `Decision, 2026-11-21` section.
