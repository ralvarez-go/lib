---
title: Decide whether identity's client can be independent
priority: p3
section: libs
---
`identityclient` is a client with its own implementation (`connectrpc/`, `facade.go`), and the dependency
is one-way: it imports `identity/v3/{auth,user,pat}` and, decisively, `identity/v3/auth/jwt` — the
client verifies tokens locally with `jwt.NewJWKSClient` / `jwt.NewVerifier` / `VerifierConfig`.

That implementation dependency is why it belongs in the identity repository (design, "Not in lib"):
the client cannot be released without the verifier it calls. The alternative, if the client should
ever stand alone, is to move the shared vocabulary into `contracts` and the verifier into its own
module, so the client depends on those instead of the service. That is a refactor of the service
itself, not part of the migration.

Gate: either the client moves with identity (current plan) or the jwt package is extracted first.

### Answered, 2026-11-13

It does not stand alone, and it should not: the client speaks `identityv1`, which only `ralvapass`
implements, so it belongs to the deployment as `ralvapass/client` — port, `wire` and one module per
transport. The identity repository keeps the framework: the domain, the otel adapter and the gin
middleware.

The dependency that made it *look* independent — `identity/v3`'s `auth/jwt` verifier — is a reason to
keep the verifier in the framework, not a reason to move the client there.
