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
