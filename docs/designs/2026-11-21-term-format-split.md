---
status: draft
project: lib
date: 2026-11-21
related: ["../backlog/pending/gj2p0h-split-term-into-a-formatting-module-and-an-interactive-one.md"]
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
bubbletea, huh, glamour, ntcharts or viper. Splitting the module boundary itself (separate tags,
separate requires) buys a consumer nothing more and costs six coordinated bumps.

## Slices, each shippable

1. **`term/format` package, root re-exports.** Move the formatting files into `term/format`, and leave
   `type Rows = format.Rows`, `var WriteTable = format.WriteTable`, … in the root so no consumer
   import changes. Gate: `go build ./...`, `task test`, and `go list -deps ./term/format` showing
   nothing beyond stdlib, lipgloss, `charmbracelet/x/{ansi,term}` and go-pretty.
2. **Subpackages import `term/format`.** `output`, `chart`, `markdown`, `cli` and the interactive
   packages move off the root for formatting symbols. Gate: unchanged for consumers; the root's
   remaining imports are cobra/pflag/bubbletea only.
3. **Module boundary.** `term/format` becomes `go.ralva.dev/lib/term/format` with its own tag only if
   a second consumer outside this repo wants it without the TUI; until then it stays a package.
4. **Drop the aliases** in a minor release once consumers' imports are the `term/format` ones, then
   remove the root's formatting files.

## Not in scope

- Anything that changes what the functions return; the split is a move.
- `term/session` (1,390 lines, `New` at 97 lines) and `term/form` (1,073) — same defect at package
  scale, tracked separately once the modules stop conflating capabilities.
