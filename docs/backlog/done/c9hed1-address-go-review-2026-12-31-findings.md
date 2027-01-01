---
title: Address Go review 2026-12-31 findings
priority: p1
section: libs
topics:
    - go-review-2026-12-31
related:
    - lib#hrmhxv
---
## Context
Portfolio Go review 2026-12-31: 64682 non-generated Go LOC across 34 module(s). Use go.ralva.dev/* personal libraries. Keep go-architect conventions; keep this task scoped.

## Findings
- [x] Add `String()` to exported iota enum type(s): `Severity` (`errkind/issue.go`), `Mode` (`http/rest/httpcache/httpcache.go`), `Action` (`nats/consume.go`), `Outcome` (`outbox/queue.go`), `Fit` (`term/chart/chart.go`), each returning `"unknown"` for unrecognized values, with table-driven tests.
- [x] Replace `sort.Slice*` (1 call) with `slices.SortFunc`: `wails/jar.go` now uses `slices.SortFunc` + `cmp.Compare` (longest path first, tie-break by name).
- [x] Replace 1 old 3-clause index loop with Go 1.22+ `for i := range n`: `nats/kv.go:141` (`for attempt := range cfg.Retries + 1`). `secrets/secrets.go:46` scans including sentinel index `len(name)` and stays unchanged; `db/postgres/copy.go:51` steps by `batchSize`; `http/gin/validator.go:185` mutates `i` inside loop.
- [x] Review `strings.Replace` calls: `wails/window/window.go:106` (`CSS_TEXT`) and `wails/shim.go:41` (`__ROUTES__`) substitute single tokens that each occur once in their embedded JS assets; `Replace(..., 1)` is intentional to avoid re-replacing inside injected CSS/JSON.
- [x] Review 49 ignored `_ = call()` sites: kept intentional `Close`/`Rollback`/`Remove`/`Terminate`/best-effort-cache/advisory-progress discards; fixed real error drops in `nats/consume.go` (`WarnContext` on `NakWithDelay`/`Term` failure, matching `ActionAck`) and `secrets/storetest/storetest.go` (fail test on `Put`/`Get` error).
- [x] Split functions >80 lines: decomposed `term/huh/build.go` `build()` (92L) into `buildBool`, `buildEnum`, `buildMultiSelect`, `buildSecret`, `buildFile`, `buildTextArea`, and `buildText` helpers.
- [x] Replace anonymous interface at `outbox/errors.go:42` with unexported named interface `permanentClassifier`.
- [x] Extract repeated string literals on touched/production paths: `http/gin/headers.go` exports `HeaderContentType` (reused in `problem_render.go`, `cors/cors.go`, `idempotency/idempotency.go`); `http/gin` and `http/nethttp` reuse `problem.CorrelationIDKey`; `http/nethttp`, `http/rest/client`, `http/rest/staticui`, and `wails/fetch.go` define package-local `headerContentType`; `outbox/storetest/queue.go` defines `testTopicEmail`; `secrets/storetest/storetest.go` defines `testSecretName`.

## Deferred / Out of Scope
- **34-module layout rationale:** deliberate one-module-per-library / one-vendor-per-module versioning (`go.ralva.dev/lib/<module>`) so consumers pull only the vendors they import, with relative paths in `go.work` and stdlib-only vocabulary modules (`errkind`, `lifecycle`, `tick`, `resilience`). Documented in `AGENTS.md` and `docs/designs/2026-11-13-library-consolidation.md`.
- **Cross-repo shared helper extractions** (require coordinated consumer migrations and additive releases across app repos):
  - `lib/conv` generics (`Ptr`/`MapPtr`/`NonNil`/`Clamp`; consolidate app copies of `DatePtr`/`TimePtr`/`DecimalPtr`/`BoolPtr`/`OptString`/`TextPtr`).
  - `lib/db/postgres` constraint-scoped `IsUniqueViolation` and pool helper (duplicated in `ralvafi` + `ralvaledger` `internal/postgres/pool.go`).
  - `lib/http/rest`/`gin` request-limit middleware, path/query params, `restconv`; `lib/rpc/grpc` or identity authservice bridge (`ralvafi` + `ralvaledger`); `lib/obs` metrics bootstrap (`ralvagym` + `ralvaledger`); `lib/mcpserver` `runBatch`/tool registration.
  - `lib/auditbus` extraction (or fold into `outbox`; duplicated 5 files, ~430L across `ralvafi` + `ralvagym`).
- **`encoding/json/v2` / `jsontext` pilot:** deferred (39 legacy `encoding/json` import sites, 0 v2); needs an isolated benchmark/compatibility pass against consumer contracts.
- **Broad non-scoped sweeps:** `map[string]any` (24 sites), 145 package-level `var`s, and large numeric literal normalization (`65535`, `10_000`, `31536000`) deferred to targeted per-module items to keep this diff minimal and API-safe.
