---
title: Decide protobuf's home
priority: p3
section: libs
---
`protobuf` (was `protokit`) has no Go package at the root: it is buf scaffolding plus generated trees.
Either keep it in `lib` as the proto build container, or move it next to `contracts` in
`ralvarez-apis` where the `.proto` sources live.

Gate: a decision, and the buf workflow keeps working either way.
