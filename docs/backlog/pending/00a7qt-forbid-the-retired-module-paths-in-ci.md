---
title: Forbid the retired module paths in CI
priority: p1
section: tooling
---
The first graft left eight modules importing the published `go.ralva.dev/<kit>` paths; they compiled
from the module cache, so the workspace linked restkit and http/rest, corekit and errkind, side by
side. Two copies of a type and `errors.As` never matches across that boundary.

Add a `task paths:check` (and a CI step) that fails on any `go.ralva.dev/` import in `*.go` or
`go.mod` that is neither `go.ralva.dev/lib/...` nor one of the modules that legitimately stay out
(`identity`, `notifier`, `contracts`).

Gate: the check fails when a retired path is reintroduced by hand.
