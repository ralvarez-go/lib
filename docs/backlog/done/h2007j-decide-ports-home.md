---
title: Decide ports' home
priority: p3
section: libs
---
`ports` is a tool (`ports.toml`, `cmd/`), currently `github.com/ralvarezdev/ports` and not on the
vanity host. Three options: move it to `go.ralva.dev/lib/ports`, keep it standalone, or retire it.
Its command also stutters today (`cmd/ports` inside module `ports`) -- `cmd/allocate` if it moves.

### Recommendation 2026-11-20
Keep it standalone, off the vanity host. It is a CLI over `ports.toml`, not a library, and the
workspace rule is one directory = one module = one published library; `go.ralva.dev/lib/ports` would
publish a command that no consumer imports. Rename `cmd/ports` to `cmd/allocate` only if it ever
moves, so the stutter is fixed at the same time.

### Decided 2026-11-20
Stay standalone and off the vanity host. No code moves; `cmd/ports` keeps its stutter until it moves,
and the rename is part of that move if it ever happens.
