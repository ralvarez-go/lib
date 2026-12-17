---
title: 'config: add the shared config sections the apps hand-roll'
priority: p2
section: libs
topics:
    - config
---
The apps repeat the same configuration sections with different env prefixes: ralvafi `internal/config` (1,168 LOC) and ralvagym (808) carry `identity.go`, `nats.go`, `metrics.go`, `notifier.go` and `secrets.go` (metrics differs by two lines), and ralvapass (505) and ralvasend (388) inline the same fields. This is row R155 `configparts` of the platform tracker, still open.

Add the sections to this kit as a subpackage (`config/sections` or `configparts`): identity (issuer, JWKS, admin URL, revocation DSN, accepted algorithms), NATS, metrics, notifier client, SMTP, web push and Valkey. Each section takes the env prefix and the defaults from the caller, exposes a struct and a bind function, and validates as one unit.

Done when at least ralvafi and ralvagym import the sections and their copies shrink, and ralvapass/ralvasend adopt what applies. Origin: layout and reuse review 2026-12-17.
**2026-12-17: first slice landed.** `config/sections` now carries `Identity`, `NATS`, `Notifier`, `SMTP`, `WebPush` and `Valkey` with their constants, defaults and the cross-section validation (`NATS.Validate(notifierEnabled)`, `WebPush.ValidateWith(notifierEnabled)`, `Notifier.WithIdentity`, `Identity.WithDefaults(app)`); `go test ./...` (102 tests) and golangci-lint are green in the config module. Metrics stays in `lib/obs/metricsserver`, which the apps already alias. Still open: the apps import the sections and delete their copies.
**2026-12-17: `sections.Secrets` added (`6a960fd`).** The credential-registry shape (`Keys`, `FileVars`) plus the shared secret key names (`database.dsn`, `identity.client_secret`, `smtp.password`, ...). The apps still keep their own lists and call `config.ResolveFileSecrets`/`viper.RejectFileSecrets`; ralvafi and ralvagym adopt it once their checkouts are free.
