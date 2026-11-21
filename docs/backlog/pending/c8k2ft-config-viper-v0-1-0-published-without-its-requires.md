---
title: 'config/viper v0.1.0 published without its requires'
priority: p2
section: libs
---
`go.ralva.dev/lib/config/viper@v0.1.0` is a published module whose `go.mod` is

```
module go.ralva.dev/lib/config/viper

go 1.27.3
```

— no `require` at all, although `load.go`, `viper.go` and `viper_test.go` import viper, pflag,
`go-viper/mapstructure/v2` and `go.ralva.dev/lib/config`. The split that moved the loader out of
`config` (m3rd86) committed the module before its first `go mod tidy`, and the tag cannot move.

It works today only by accident: a consumer's `go mod tidy` sees the imports in the module's zip and
adds those packages as *indirect* requires of its own. So the module builds, but its dependency set is
invisible in its own file, every consumer resolves whatever versions its graph happens to select, and
`go work sync` in `lib` wants to write the requires into the committed file (that is how the defect
surfaced, on 2026-11-21).

### Gate
- `go.mod` lists the four direct requires and their indirect closure.
- A scratch module that imports `go.ralva.dev/lib/config/viper` at the new tag and runs
  `go mod tidy` has no `// indirect` entry for viper, pflag or mapstructure — only the module itself.
- `go build` and `go test -short` pass with `GOWORK=off` (the module alone) and inside the workspace.
- One patch tag, `config/viper/v0.1.1`; the four consumer repositories pick it up in their next window
  (`m3rd86`), not before.

Source: `go work sync` in `lib`, 2026-11-21, while retiring `protobuf`.
