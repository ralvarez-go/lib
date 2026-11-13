---
title: Verify no module links two copies of the same code
priority: p3
section: libs
---
The retired-path bug (see the CI item) was silent because the old modules were in the module cache.
A one-off audit proves the current tree is clean: for every module, `go list -deps ./...` must not
name a retired `go.ralva.dev/<kit>` package, and `go list -m all` must not list one either.

Gate: no retired path in the dependency graph of any module.
