---
title: Read through the lint exclusions
priority: p2
section: libs
---
`.golangci.yml` carries scoped exclusions that came from the source repositories' own configs: fixture
packages (`storetest`, `pgtest`, `valkeytest`, `gintest`, `testcontainer`), `migrate/`, `examples/`,
`_test.go` for a handful of linters, and `errors.Join(`/connect's `Interceptor` in the settings.

That is the one place where "0 issues" can hide something. Read each rule once, keep the ones whose
reason is still true, and delete the rest: an exclusion whose reason has gone is a silent hole.
Gate: every rule has a one-line reason in the file, and `task lint` still passes without it.
