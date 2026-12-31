# config/koanf

`go.ralva.dev/lib/config/koanf` — the koanf twin of [`config/viper`](../viper): the same `Load[T]`
loader — flag > environment > TOML > default, per-key environment bindings, a `CONFIG_FILE_<service>`
override, unknown file keys rejected, optional validator — built on `github.com/knadh/koanf/v2`.
`config/viper` stays until every consumer has migrated; new services start here.

```go
type Config struct {
    Addr  string `mapstructure:"addr"`
    Level int    `mapstructure:"level"`
}

cfg, err := koanflib.Load[Config](koanflib.Options[Config]{
    Service:  "svc",
    Defaults: map[string]any{"addr": ":9000", "level": 1},
    Env:      map[string]string{"addr": "SVC_ADDR"},
    Flags:    flags, // a *pflag.FlagSet; only flags the caller set take part
    Validate: func(c *Config) error { return nil },
})
```

| symbol | what it is |
| --- | --- |
| `Load[T]` | defaults → TOML file → environment → flags, then decode, then validate |
| `Options[T]` | the sources: `Service`, `Defaults`, `Env`, `Flags`, `Validate`, `Dirs` |
| `BindEnv` | resolve `<VAR>_FILE` and merge one environment value into a `*koanf.Koanf` |
| `RejectFileSecrets` | fail when a committed TOML file defines a key that must come from the environment |
| `EnvConfigFilePrefix` | `CONFIG_FILE_`; the override is `CONFIG_FILE_<service>` |

## Secrets

Secrets never live in the TOML file: they come from the environment, inline or through `<VAR>_FILE`
(the parent `config` package's convention, resolved by `BindEnv` and the loader).
`RejectFileSecrets` turns a secret found in a committed TOML into a startup error; non-TOML files are
not checked, so legacy YAML deployments keep working until they migrate.

## The file

The file is optional. `CONFIG_FILE_<service>` names an explicit path and must be readable — a typo
fails startup instead of falling back. Otherwise `<service>.toml` is searched in `Dirs`, defaulting to
`.`, `config/`, `/etc/` and `/etc/<service>/`.
