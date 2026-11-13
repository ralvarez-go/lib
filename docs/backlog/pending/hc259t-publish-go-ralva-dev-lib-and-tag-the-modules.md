---
title: Publish go.ralva.dev/lib and tag the modules
priority: p0
section: tooling
---
The vanity entry and the tags gate everything else: until `go.ralva.dev/lib` resolves, no consumer
can fetch a module, and the workspace keeps its `replace ... v0.0.0 => ./<module>` lines because a
require on an unpublished private module cannot be resolved by the module graph.

1. `go-vanity/src/modules.js`: replace the 20 library entries with `lib` (22 if `stylecheck` and `governance` move too), keep `OWNER_OVERRIDES`.
   Deploy the Worker, then `curl -s "https://go.ralva.dev/lib?go-get=1" | grep go-import`.
2. Tag each module at its carried-forward version: `task tag MODULE=<dir> VERSION=<x.y.z>`
   (`task tag` pushes; the owner runs it).
3. Drop the `replace` lines from `go.work` and the `v0.0.0` requires become real versions.

Gate: `GOPROXY=direct GOMODCACHE=$(mktemp -d) go list -m go.ralva.dev/lib/errkind@v0.7.0` resolves.
