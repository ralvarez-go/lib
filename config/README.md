# viperkit

File-sourced secrets for Go configs: for an environment variable `VAR`, an
accompanying `VAR_FILE` may point at a file whose contents become `VAR`. This
lets a deployment mount secrets as files — Docker Compose `secrets:`, systemd
`LoadCredential=`, Kubernetes projected volumes — instead of putting the value
in the environment, the same shape cloudflared's `TUNNEL_TOKEN_FILE` uses.

The root package is stdlib-only; the viper-specific helpers live in the
`viperconfig` subpackage, so a consumer that only needs file resolution never
compiles viper.

---

## Why

A secret in the environment is readable from `/proc/<pid>/environ`, shows up in
`docker inspect`, and is easy to leak into logs. A file can be mounted
read-only, owned by one uid, and read once. `viperkit` makes the two
interchangeable at config-load time: resolve every `<VAR>_FILE` into `<VAR>`
**before** the env bindings run, and the rest of the app cannot tell the
difference.

---

## API

```go
// github.com/ralvarezdev/viperkit
func FileSecretName(variable string) string          // variable + "_FILE"
func ResolveFileSecret(variable string) (ok bool, err error)
func ResolveFileSecrets(vars ...string) error

// github.com/ralvarezdev/viperkit/viperconfig
func RejectFileSecrets(v *viper.Viper, keys ...string) error
func BindEnv(v *viper.Viper, key, envVar string) error
```

Semantics: an **unset or empty** `<VAR>_FILE` is a no-op; a **set but
unreadable** file is an error (fail closed rather than run without a secret); a
trailing newline is trimmed.

---

## Usage

Without viper:

```go
if err := viperkit.ResolveFileSecrets(
    "FINANCE_DATABASE_DSN",
    "FINANCE_AUTH_JWT_SECRET",
    "FINANCE_AUTH_BACKUP_CODE_PEPPER",
); err != nil {
    return err
}
```

With viper — resolve and bind in one call, and reject secrets committed in a
TOML file:

```go
v := viper.New()
v.SetConfigFile("config.toml")
_ = v.ReadInConfig()

if err := viperconfig.RejectFileSecrets(v,
    "auth.jwt_secret", "auth.seed_password", "database.dsn"); err != nil {
    return err
}
if err := viperconfig.BindEnv(v, "auth.jwt_secret", "FINANCE_AUTH_JWT_SECRET"); err != nil {
    return err
}
```

Then a deployment sets either `FINANCE_AUTH_JWT_SECRET=…` **or**
`FINANCE_AUTH_JWT_SECRET_FILE=/run/secrets/finance-jwt-secret`.

---

## Layout

- root `viperkit` — stdlib-only file resolution.
- `viperconfig` — viper integration (owns the viper dependency).

## Development

```sh
task test      # go test -race -count=1 ./...
task lint      # golangci-lint
task check     # fmt + align + lint + scan (pre-commit gate)
task tag VERSION=0.1.0
```
