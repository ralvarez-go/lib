---
status: accepted
project: lib
date: 2026-11-21
related: ["../backlog/archive/gj2p0h-split-term-into-a-formatting-module-and-an-interactive-one.md"]
---

# Splitting `term`

`term` is one module selling three capabilities: formatting a value to stdout, an interactive TUI, and
a cobra facade over both. A consumer that wants `WriteTable` compiles cobra, bubbletea, huh, glamour,
ntcharts and viper — 15 direct dependencies, the largest public surface in the estate by 3x, and the
module most likely to be copied instead of imported.

## What is there now

35 files, 4,562 lines in the root, plus 12 subpackages. The root imports no subpackage; every
subpackage imports the root.

| root file | exported | needs |
|---|---|---|
| `table.go` (341) | `Rows`, `WriteTable`, `WriteTableStyled`, `SortRows`, `MatchHeader`, `ColumnIndex` | go-pretty |
| `text.go`, `align.go` | `Width`, `Wrap`, `Truncate`, `PadLeft`, `PadRight`, `MaxWidth`, `NarrowWidth`, `IsNarrow`, `SelectAlign`, `SelectAligns` | none |
| `theme.go`, `banner.go`, `status.go`, `capability.go`, `marks.go` | `Theme`, `ThemeFor`, `Themes`, `BannerSpec`, `RegisterStatus`, `Capability`, `IsTTY`, `ColorEnabled`, `ParseColorMode`, … | lipgloss |
| `errors.go` | `FieldError`, `NewFieldError`, `FieldErrors` | none |
| `result.go` (687) | `NewResultView`, `StripANSI` | bubbletea, bubbles |
| `keys.go` | `KeyMap`, `DefaultKeyMap` | bubbletea |
| `progress.go` | `WithProgress`, `ProgressFromContext` | bubbles/progress |
| `confirm.go`, `view.go` | `Confirm`, `IsDestructive`, `MarkDestructive`, `MarkTableView`, `WithCapture`, `ExcludeFormFlags`, … | cobra, bubbletea |

## Target

| module | packages | may import |
|---|---|---|
| `term/format` | new: the table, text, align, theme, banner, status, capability, marks files | stdlib, lipgloss, `charmbracelet/x/{ansi,term}`, go-pretty |
| `term` (root) | cobra facade: `Confirm`, `IsDestructive`, `MarkDestructive`, `MarkTableView`, capture, flag resets, `FieldError` | `term/format`, cobra, pflag |
| `term/session`, `term/form`, `term/huh`, `term/settings` | unchanged paths, interactive | bubbletea, huh, viper, `term/format` |
| `term/output` | unchanged | `term/format` instead of root |
| `term/chart`, `term/markdown`, `term/cli` | unchanged | `term/format` + the interactive half they already use |

One module, not five, in the first slice: the win is that `term/format` compiles without cobra,
bubbletea, huh, glamour, ntcharts or viper. Splitting the module boundary itself is a publishing
decision rather than a code one, and it is settled — with measurements — at the end of this document.

## Slices, each shippable

1. **`term/format` package, root re-exports.** Move the formatting files into `term/format`, and leave
   `type Rows = format.Rows`, `var WriteTable = format.WriteTable`, … in the root so no consumer
   import changes. Gate: `go build ./...`, `task test`, and `go list -deps ./term/format` showing
   nothing beyond stdlib, lipgloss, `charmbracelet/x/{ansi,term}` and go-pretty.
2. **Subpackages import `term/format`.** `output`, `chart`, `markdown`, `cli` and the interactive
   packages move off the root for formatting symbols. Gate: unchanged for consumers; the root's
   remaining imports are cobra/pflag/bubbletea only.
3. **Module boundary — decided, not now.** Measured below: the gate is unmet, so `format` and
   `result` stay packages of the `term` module.
4. **Drop the aliases — moot without 3.** They are the API, not a transition: a consumer that reaches
   formatting through `term` keeps working and there is no second name to retire.

## Decision, 2026-11-21: no module boundary

The gate was "a second consumer outside this repo wants it without the TUI". Measured, not assumed:

- **Nobody imports the packages.** `grep -rn '"go.ralva.dev/lib/term/\(format\|result\)"' ~/Dev`
  outside this repository returns nothing. The only way a consumer reaches them is the root aliases.
- **The consumers that look like the case are not.**
  - `ralvagym` calls `term.Theme`, `term.TokyoNight`, `term.WriteTable`, `term.ParseColorMode`,
    `term.ColorEnabled`, `term.NewCapability` and `term/chart.Sparkline` — the rendering half with no
    interactive call — but it needs `term/chart`, which stays in the root module, so it would keep
    requiring the root module after the split.
  - `ralvadocket` and `autobacklog` build `rdk` and use `term/output` + `term/cli`; `output/chart.go`
    imports `term/chart`. Same outcome.
  - `ralvafi`, `ralvaskills` and `autoreports` are interactive, session and all.
- **What a formatting-only consumer pays today.** A scratch module importing `term/format` and nothing
  else, fresh cache, `go mod tidy`: 75 modules in the build list and 77 MB of module cache, with
  cobra, bubbletea, huh, glamour, ntcharts and viper all present because the root `go.mod` requires
  them. The same package with its own `go.mod` measures 33 modules. The 42-module difference is real
  and no consumer is on the paying side of it.

Splitting `format` and `result` alone adds two modules, two tag lines and a tag-ordering rule, and
changes no consumer's build list. The packages stay where they are.

**The seam consumers sit behind is render vs interactive, not format vs root.** `format`, `result`,
`chart`, `output` and `markdown` render; `session`, `form`, `huh`, `settings`, `cli`, `datepicker`,
`history` and `prefs` are interactive. That cut drops cobra, huh, viper and glamour from a rendering
consumer's build list — bubbletea, ntcharts and asciigraph stay, because `term/chart` renders through
them. It is a larger release than these slices: the render half becomes one module and
`output/chart.go` moves beside `chart`.

**Trigger**, so this is not re-argued from scratch: a consumer outside this repository imports
`go.ralva.dev/lib/term/format` or `term/result` and neither the root, `term/chart` nor an interactive
subpackage. Nothing else reopens it.

## Not in scope

- Anything that changes what the functions return; the split is a move.
- `term/session` (1,390 lines, `New` at 97 lines) and `term/form` (1,073) — same defect at package
  scale, tracked separately once the modules stop conflating capabilities.
