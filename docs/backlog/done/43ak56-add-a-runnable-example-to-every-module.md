---
title: Add a runnable Example to every module
priority: p2
section: libs
---
`grep -rn "^func Example" --include=*_test.go` returns 0 across all 24 modules. Godoc and
pkg.go.dev therefore show no usage at all; the READMEs carry it, but they are not where a Go
consumer looks first.

### Gate
- One `ExampleX` per module for its primary entry point (`ExampleNew`, `ExampleServe`,
  `ExampleNotify`, `ExampleNotifyContext`, …), with asserted output where it is deterministic.
- `go test` green in every module; no API change.

Source: `/tmp/opencode/hygiene-report-2026-11-20.md` §F3.
