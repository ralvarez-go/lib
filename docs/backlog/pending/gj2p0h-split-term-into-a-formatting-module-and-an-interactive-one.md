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
