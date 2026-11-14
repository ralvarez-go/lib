---
title: Unify the identity auth import alias
priority: p3
section: libs
---
`go.ralva.dev/identity/v3/auth` is imported as `identityauth` in 53 files and `libauth` in 52 — two
names for one package, roughly half and half across the estate. It predates this migration but makes
the code harder to grep.

Pick one (`identityauth` says which service; `libauth` should stay for `go.ralva.dev/lib/*`) and rename
in one pass.
