---
title: Decide ports' home
priority: p3
section: libs
---
`ports` is a tool (`ports.toml`, `cmd/`), currently `github.com/ralvarezdev/ports` and not on the
vanity host. Three options: move it to `go.ralva.dev/lib/ports`, keep it standalone, or retire it.
Its command also stutters today (`cmd/ports` inside module `ports`) -- `cmd/allocate` if it moves.
