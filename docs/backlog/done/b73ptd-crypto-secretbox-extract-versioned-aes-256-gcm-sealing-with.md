---
title: 'crypto/secretbox: extract versioned AES-256-GCM sealing with AAD binding'
priority: p2
section: libs
topics:
    - crypto
    - secrets
---
`go.ralva.dev/identity` (`auth/totp`) already implements versioned AES-256-GCM sealing (`enc:v<N>:...`, key-ring rotation, and AAD binding via `SecretBinding` / `BoundSecretBox`). Downstream apps like `ralvadocket` (per-workspace GitHub App OAuth tokens) and future integrations (`ralvafi`, etc.) need the same primitive to seal per-user external credentials at rest in Postgres.

Scope:
- Add a small stdlib-only module/package (`crypto/secretbox`, or top-level `secretbox` / `secrets/secretbox` matching `go.ralva.dev/lib` flat module layout + `task stdlib:check`) with versioned key ring, AAD-bound `Seal`/`Open`, `Reseal` for key rotation, strict sentinel errors, and zero non-stdlib dependencies.
- Keep `task stdlib:check`, `task check`, and `task test` green with unit tests covering tampered ciphertext, wrong AAD, key rotation (`Reseal`), malformed envelopes, and unknown key versions.

Done when tagged/published, unit-tested, and adopted by `ralvadocket` (and optionally `identity`).

Status 2026-12-17: added top-level stdlib-only module `go.ralva.dev/lib/secretbox` v0.1.0 (`enc:v<N>:aes256gcm-aad:...` envelope, keyring rotation, AAD binding, `Reseal`, strict sentinels; tests cover tampering, wrong AAD, malformed envelopes, unknown/retired versions and rotation; `task stdlib:check` includes it). AES-256-GCM is symmetric and post-quantum adequate, with the scheme label reserving room for a future hybrid ML-KEM envelope. Adopted by `ralvadocket` for per-workspace GitHub OAuth token sealing (`06nmmg`). Done.
