# secrets

`go.ralva.dev/lib/secrets` — a store for secrets a service creates or reads **at run time**: a VAPID private key generated when an
application is registered, for example. Secrets an operator places by hand stay files read by reference (`*_FILE`); this is not
for them.

```go
store, _ := openbao.New(openbao.Config{
    Address:      "http://openbao:8200",
    RoleIDFile:   "/run/secrets/openbao-role-id",
    SecretIDFile: "/run/secrets/openbao-secret-id",
    Prefix:       "ralvasend", // the service's policy is one path: secret/data/ralvasend/*
})
err := store.Put(ctx, "vapid/repuestos", privateKey)
value, err := store.Get(ctx, "vapid/repuestos") // errors.Is(err, secrets.ErrNotFound)
```

| package | what it is |
| --- | --- |
| `secrets` | `Store` (`Put`, `Get`, `Delete`), `ErrNotFound`, `ErrUnavailable`, `ErrInvalidName`, `ValidName` |
| `secrets/memory` | in-memory store for tests |
| `secrets/openbao` | OpenBao / Vault KV v2 over `net/http`, AppRole login |
| `secrets/storetest` | the contract every adapter's tests run |

The module imports only the standard library: the OpenBao adapter speaks the HTTP API directly, so no vendor SDK enters a consumer's
module graph.

## OpenBao adapter

- **Login:** AppRole. The role-id and secret-id are read from files on every login, so a rotated secret-id needs no restart. The
  token is renewed at 80 % of its lease, and once more if the server answers 403.
- **Values** are stored base64 under one key (`value`), so binary keys survive. Names are slash-separated paths under `Prefix`.
- **`Delete`** is a soft delete of the latest version (an operator can undelete). The policy needs `create`, `read`, `update` and
  `delete` on `<mount>/data/<prefix>/*`.
- **Failures:** an unreachable, sealed or refusing server is `ErrUnavailable`; a missing name is `ErrNotFound`. An error never
  carries a response body or a credential.
- There is no cache: a caller that reads on a hot path caches the result itself.

`TestAgainstARealServer` runs the contract against a live server when `OPENBAO_TEST_ADDR`, `OPENBAO_TEST_ROLE_ID_FILE` and
`OPENBAO_TEST_SECRET_ID_FILE` are set; it was run against OpenBao 2.7.2.
