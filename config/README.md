# config

File-sourced secrets for Go configs: for an environment variable `VAR`, an
accompanying `VAR_FILE` may point at a file whose contents become `VAR`. This
lets a deployment mount secrets as files — Docker Compose `secrets:`, systemd
`LoadCredential=`, Kubernetes projected volumes — instead of putting the value
in the environment, the same shape cloudflared's `TUNNEL_TOKEN_FILE` uses.

The root package is stdlib-only; the koanf-specific helpers live in the
`koanf` subpackage (`config/koanf`), so a consumer that only needs file
resolution never compiles koanf.

---

## Why

A secret in the environment is readable from `/proc/<pid>/environ`, shows up in
`docker inspect`, and is easy to leak into logs. A file can be mounted
read-only, owned by one uid, and read once. `config` makes the two
interchangeable at config-load time: resolve every `<VAR>_FILE` into `<VAR>`
**before** the env bindings run, and the rest of the app cannot tell the
difference.

---

## API

```go
// go.ralva.dev/lib/config
func FileSecretName(variable string) string          // variable + "_FILE"
func ResolveFileSecret(variable string) (ok bool, err error)
func ResolveFileSecrets(vars ...string) error

// go.ralva.dev/lib/config/koanf
func RejectFileSecrets(path string, k *koanf.Koanf, keys ...string) error
func BindEnv(k *koanf.Koanf, key, envVar string) error
func Load[T any](o Options[T]) (*T, error)          // flag > env > TOML > default
```

Semantics: an **unset or empty** `<VAR>_FILE` is a no-op; a **set but
unreadable** file is an error (fail closed rather than run without a secret); a
trailing newline is trimmed.

---

## Usage

Without koanf:

```go
if err := config.ResolveFileSecrets(
    "FINANCE_DATABASE_DSN",
    "FINANCE_AUTH_JWT_SECRET",
    "FINANCE_AUTH_BACKUP_CODE_PEPPER",
); err != nil {
    return err
}
```

With koanf — resolve and bind in one call, and reject secrets committed in a
TOML file (see [`koanf/README.md`](koanf/README.md) for `Load[T]`):

```go
if err := koanflib.RejectFileSecrets(path, fileKoanf,
    "auth.jwt_secret", "auth.seed_password", "database.dsn"); err != nil {
    return err
}
if err := koanflib.BindEnv(k, "auth.jwt_secret", "FINANCE_AUTH_JWT_SECRET"); err != nil {
    return err
}
```

Then a deployment sets either `FINANCE_AUTH_JWT_SECRET=…` **or**
`FINANCE_AUTH_JWT_SECRET_FILE=/run/secrets/finance-jwt-secret`.

---

## Layout

- root `config` — stdlib-only file resolution.
- `koanf` — koanf v2 integration (owns the koanf dependency). `config/viper`
  was retired in `02f8c2f` (after `config/koanf/v0.1.0` in `8849fc5`); historical tags
  remain available for legacy consumers (e.g. `uns-platform` still pins `v0.1.2`).

## Development

```sh
task test      # go test -race -count=1 ./...
task lint      # golangci-lint
task check     # fmt + align + lint + scan (pre-commit gate)
task tag VERSION=0.1.0
```
