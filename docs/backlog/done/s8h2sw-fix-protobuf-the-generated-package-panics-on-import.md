---
title: 'Fix protobuf: the generated package panics on import'
priority: p1
section: libs
---
Importing `go.ralva.dev/lib/protobuf/gen/go/ralvarezdev/common/v1` panics during `init`, so no
consumer can use the module at all. Found while adding an example: the example test panicked instead
of running.

### Reproducer
```
$ cd protobuf && go run ./cmd-that-imports-commonv1
panic: runtime error: slice bounds out of range [-4:]
google.golang.org/protobuf/internal/filedesc.(*File).unmarshalSeed(...)
	google.golang.org/protobuf@v1.36.12/internal/filedesc/desc_init.go:174
go.ralva.dev/lib/protobuf/gen/go/ralvarezdev/common/v1.init.0()
	gen/go/ralvarezdev/common/v1/date.pb.go:127
```

### What is known
- The generated header says `protoc-gen-go v1.36.12`, the same version as the runtime require, so this
  is not the usual generator/runtime skew.
- The raw descriptor in `date.pb.go` is 200 bytes and the decoder walks off the end — the embedded
  descriptor is corrupt or was written by a generator the header does not name.
- The module has **no tests**, which is why a panic on import survived: nothing ever ran it.
- Regenerating needs the Buf module for protovalidate (`pagination.proto` imports
  `buf/validate/validate.proto`), and the module has no `buf.yaml`, no `buf.gen.yaml` and no lockfile,
  so there is nothing to reproduce the current output with.
- The `.proto` still declares `option go_package = "go.ralva.dev/protokit/gen/go/..."`, a retired path.

### Gate
- A test that imports the generated package and marshals one message, so a panic cannot return.
- Regeneration committed with the Buf config that produced it (`buf.yaml`, `buf.gen.yaml`, lockfile)
  and `go_package` pointing at `go.ralva.dev/lib/protobuf`.

Related: `vq3bdd` decides whether this module moves next to `contracts`; either decision needs the
panic fixed first, because a module that crashes on import has no consumers to move.

### Fixed 2026-11-20, protobuf v0.3.1
- Regenerated from the protos with `buf` and `protoc-gen-go` pinned in `mise.toml`, plus a committed
  `buf.yaml`, `buf.gen.yaml` and `buf.lock`: `task proto:generate` now reproduces the output.
- `option go_package` is `go.ralva.dev/lib/protobuf/...` in all four protos, so the descriptor no
  longer disagrees with the code it labels.
- `gen/.../roundtrip_test.go` imports the package and marshals one message: the panic cannot return
  silently. `go test ./protobuf/...` passes.
