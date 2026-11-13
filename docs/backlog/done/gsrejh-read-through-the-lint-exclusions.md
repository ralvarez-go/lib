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

### Done, 2026-11-13

Each rule was tested by removing it and linting the modules it could affect, and each linter inside
it by whether it actually fired.

| Rule | Kept | Dropped | Why |
|---|---|---|---|
| `(storetest\|pgtest)/` | `mnd`, `thelper`, `wrapcheck` | `goconst`, `dupl`, `funlen`, `gocyclo` | only the three fire (74 `mnd` and 27 `thelper` in `storetest`, `wrapcheck` in both); the rest were speculation |
| `examples/` | `mnd` | `goconst`, `dupl`, `funlen`, `gocyclo`, `errcheck` | only `mnd` fires (10 chart sizes in `term/examples`) |
| `migrate/` | `wrapcheck` | — | load-bearing for `webpush/migrate` |
| `_test\.go` | `goconst`, `errcheck`, `forcetypeassert` | `dupl`, `nestif`, `gosec`, `funlen`, `gocyclo` | the three fire; the rest do not |

Also dropped from the fixture rule's path: `valkeytest`, `gintest`, `testcontainer` — none of them
produced a finding.

The one thing that made this hard, and is now a comment in the file: **`path:` values are matched
relative to the module root** (`relative-path-mode: gomod`), so `migrate/` covers
`db/postgres/migrate`, `db/sqlite/migrate` and `webpush/migrate` alike — `webpush/migrate/` matches
nothing.

One code fix came out of it: `http/gin/idempotency`'s test asserted `who.Load().(string)` unchecked,
and the `db/postgres` `Version`/`Status` helpers were re-checked (they already wrapped).
