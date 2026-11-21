---
title: Split the term session and form packages at their seams
priority: p2
section: libs
---
`term/session` and `term/form` are the last package-scale copy of the defect the `format`/`result`
split fixed one level down: one file per package holding everything at once. `session/session.go` was
1,391 lines and `form/form.go` 1,074, and `session.New` was 98 lines — the only function over 90 in
the estate.

This is not a module boundary question. Both packages are single capabilities with their own tests,
and no consumer would gain from a separate tag; the fix is file-level seams and one oversized
function, which keeps the import path and the API.

### Slice 1, 2026-11-21: files split on the seams, `New` decomposed
- `session`: `new.go` (construction and the picker), `tree.go` (cobra tree → items and the group
  delegate), `update.go` (the tea update loop and its screens), `view.go` (rendering, help, toast),
  `theme.go`, `progress.go`, `prefill.go`. `session.go` keeps the API types, constants and lifecycle.
- `form`: `options.go` (flag → `Field` translation and the `Options` builders), `field.go` (value,
  selection, argv, validation), `model.go` (the huh model), `form.go` (the `Kind` type and constants).
- `New` 98 → 37 lines, through `Config.defaults` (keymap, form options, runnable, prompt) and
  `Config.picker` (items, history, bindings). The stored-theme retint that used to happen after the
  list was built is now passed into `picker`, so the list is tinted once with the resolved colors.
- Gate: `go doc -all` for both packages is byte-identical before and after, and the 75 tests pass
  unchanged. A refactor with a diff in `go doc` would be a behavior change sneaking in.

### Next
- `session/update.go` (398) and `session/session.go` (378) are the largest files left in the module;
  the next cut is one file per screen (`picker`, `form`, `result`, `theme`, `help`).
- `term/result.go` (687 lines in the root) and `term/huh/huhform.go` have the same defect at a smaller
  scale, and `term/output/output.go` (381) is the last file over 300 in the non-TUI half.
- Nothing here needs a module split unless a consumer asks for one, which is the same gate as
  [`docs/designs/2026-11-21-term-format-split.md`](../../designs/2026-11-21-term-format-split.md).
