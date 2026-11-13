---
title: Review the deadcode hits per module
priority: p2
section: libs
---
`deadcode -test ./...` reports exported functions with no in-repository caller. For a library that is
expected -- the caller is a consumer -- so each hit needs a decision, not a deletion:

- `wails/window.Options`, `lifecycle.Group.Context`, `webpush/migrate.NewProvider`: public API with
  no in-repo test. Either add a test or confirm a consumer uses it.
- `term/output.RenderOne`, `RenderRows`: check whether `Render` supersedes them.
- `term/confirm.StdioIsTerminal` + `isCharDevice`: reached only through other package functions.

Gate: every hit is either tested, documented as consumer-only, or removed.
