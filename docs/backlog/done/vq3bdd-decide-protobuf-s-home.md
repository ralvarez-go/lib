---
title: Decide protobuf's home
priority: p3
section: libs
---
`protobuf` (was `protokit`) has no Go package at the root: it is buf scaffolding plus generated trees.
Either keep it in `lib` as the proto build container, or move it next to `contracts` in
`ralvarez-apis` where the `.proto` sources live.

Gate: a decision, and the buf workflow keeps working either way.

### Evidence gathered 2026-11-13

- Nothing in the workspace imports it: no `go.mod` under `lib/` requires
  `go.ralva.dev/lib/protobuf`, and no package imports it.
- It is not the identity API's home either: the service contracts live in
  `go.ralva.dev/contracts` (`ralvarez-apis`), which no module here requires.
- What it does hold is `proto/ralvarezdev/common/v1` — `date`, `error`, `money`, `pagination` — plus
  their generated Go, i.e. the proto mirror of `conv` and `errkind`.

### Recommendation

Move it next to `contracts` in `ralvarez-apis`. It generates code nobody here consumes, and it is the
only `.proto` source in a workspace whose job is Go plumbing. After the move, `lib` holds no proto
sources and no contract-generated Go: every module imports the standard library plus its own vendor.

### Duplication found 2026-11-13

`lib/protobuf/proto/ralvarezdev/common/v1/` holds `date.proto`, `error.proto`, `money.proto` and
`pagination.proto` — the **same four** that `contracts/proto/ralvarezdev/common/v1/` holds, and the
ones `identityclient` imports as `commonv1`. Two homes for one schema.

That settles the item: `protobuf` duplicates contracts and nothing in `lib` imports it, so it moves
next to `contracts` (or is retired there), and `lib` keeps no `.proto` sources.

### Decision 2026-11-20: move it next to `contracts`
Three more facts settled it:
- The generated Go **panics on import** (`s8h2sw`), so the module has no working consumers to keep.
- The `.proto` still declares `option go_package = "go.ralva.dev/protokit/gen/go/..."`, a retired
  path, and there is no `buf.yaml`, `buf.gen.yaml` or lockfile here to regenerate it.
- The four schemas are byte-for-byte the ones `contracts` already holds.

So `lib` holds no `.proto` sources and no contract-generated Go. The move keeps the schemas next to
the language they publish, and `s8h2sw` is fixed where the generator config lives.

### Settled, not yet executed
The decision is made: `protobuf` moves to `ralvarez-apis` beside `contracts`. The move itself lives
in that repository, so this item closes when `lib` no longer holds `proto/` or `gen/`. Until then
`lib` still ships a module that panics on import (`s8h2sw`), so the move and the fix can be one
change: regenerate where the schemas live, consume the generated Go from there.

### Done 2026-11-21: moved to `ralvarez-apis/contracts`
- `contracts/proto/ralvarezdev/common/v1/{date,error,money,pagination}.proto` is byte-for-byte the
  same schema, differing only in `go_package`, and
  `contracts/gen/go/ralvarezdev/common/v1/` is the generated Go consumers already import as
  `commonv1`. There was nothing left to move: `lib` was a second copy.
- Deleted `lib/protobuf/` (`proto/`, `gen/`, buf config, module). Nothing in the workspace required
  `go.ralva.dev/lib/protobuf`, so no require changed.
- Dropped `./protobuf` from `go.work`, the `proto:generate` task, and the `buf` +
  `protoc-gen-go` pins; README's status list and "what is not here" table follow.
- The published tags (`protobuf/v0.3.0`, `v0.3.1`) stay as they are: a tag names a commit, and
  moving or deleting one breaks every checksum that resolved it.
- Gate: `task check` and `task test:short` pass with the module gone.
