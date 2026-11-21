---
title: Move notifierclient to ralvasend and adopt the notifier library
priority: p1
section: consumers
---
`ralvasend` is the notifier deployment — "one deployable that delivers email and web push", serving
`notifierv1connect` and `notifieradminv1connect`. `notifier` is the framework library it was extracted
from (channel, health, memory, postgres, notifiertest; no `cmd/`).

1. `notifierclient` -> `ralvasend/client` (single package: client.go, pusher.go, prune.go,
   tokenfunc.go), rewritten onto `lib/email`, `lib/webpush`, `lib/rpc/connectrpc`. Tag
   `ralvasend/client/vX.Y.Z`.
2. **`ralvasend` adopts `go.ralva.dev/notifier`.** It does not import the library today, so the
   delivery logic — idempotent enqueue, the worker with backoff, permanent-failure classification,
   rate limits, attempt history, dead letters, outbox events — lives twice. That is the largest
   duplication left in the estate.

Gate: `ralvasend` imports `notifier` for delivery, `ralvasend/client` is the only client of its API,
and the outbox events before and after match.

Plan: `docs/plans/2026-11-13-estate-surfaces-plan.md` workstream B.

### Done 2026-11-21
- `ralvasend/client` (v0.2.x) is the client; it already imported `lib/email`, `lib/webpush` and
  `lib/rpc/connectrpc`, so step 1 was closed by the consumer sweep.
- **Upstream first:** `go.ralva.dev/notifier` v0.3.0 carries what the deployment had grown and the
  library lacked — `Application`/`PushSettings`/`ApplicationStore`/`ApplicationBook`, goose
  `00011_applications`, the applications queries and seed methods, `mail.Router.WithRegistry`,
  `webpush.Router.WithRegistry`, `SenderCatalog.WithApplications`. Tagged on `9c3d0be`.
- `ralvasend` `24a611e` deletes the 13k-line copy: `notifier/{*.go,channel,health,memory,postgres}`,
  `db/` and `sqlc.yaml`. What stays is deployment-only: `notifier/{connectrpc,grpc,wire,serviceauth,
  operatorauth,admin/{connectrpc,rest},dispatch/natsjs}`.
- Gate: `go.ralva.dev/notifier v0.3.0` is the delivery domain; the only importer of the local
  `notifier/*` packages is the adapters and bootstrap; `task lint`, `task test` and `task test:race`
  pass, conformance included; the outbox events are the same code they were.
- Same goose table (`notifier_service_schema_version`) and identical migration files, so a deployed
  database re-runs nothing. The sqlc task and CI job are removed here; the schema and queries moved
  with the library.

Not cut: a `ralvasend` release tag. The v0.5.0-rc line is a release decision, and the two
docker-compose files were already dirty in the worktree and stay untouched.
