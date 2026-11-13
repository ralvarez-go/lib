# sqlitekit

One correct way to open SQLite databases from Go with the pure Go
[modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) driver (no cgo):
WAL, foreign keys and a busy timeout applied to every pooled connection, a
single-connection default, an in-memory helper for tests and embedded
[goose](https://github.com/pressly/goose) migrations. The SQLite counterpart
of [pgkit](https://github.com/ralvarezdev/pgkit).

## Why

PRAGMAs sent with `db.Exec` only reach the one pooled connection that ran
them. sqlitekit puts every pragma in the DSN as `_pragma=name(value)`, which
the driver applies to each connection it opens.

---

## Packages

- **`sqlitekit` (root)** — `Open`, `OpenMemory`, `DSN`, `Config`; depends on modernc.org/sqlite only
- **`migrate`** — embedded goose migrations per module (`Up`, `Down`, `Version`, `Status`, `Open`, `OpenMemory`) with its own version table and no goose global state; the only package importing goose

---

## Usage

```go
db, err := sqlitekit.Open(ctx, "data/app.db", sqlitekit.Config{})
```

`Config{}` means WAL, `synchronous=NORMAL`, foreign keys on, a 5 second busy
timeout and `MaxOpenConns` 1.

```go
type Config struct {
    BusyTimeout        time.Duration // zero = 5s, negative = no wait
    MaxOpenConns       int           // zero = 1
    Journal            JournalMode   // zero = JournalWAL
    Synchronous        Synchronous   // zero = SynchronousNormal
    DisableForeignKeys bool          // zero = foreign keys enforced
}

func Open(ctx context.Context, path string, cfg Config) (*sql.DB, error)
func OpenMemory(ctx context.Context, cfg Config) (*sql.DB, error)
func DSN(path string, cfg Config) string
```

`OpenMemory` returns a uniquely named shared-cache in-memory database, so
every pooled connection sees the same data and separate calls stay isolated.

Migrations:

```go
//go:embed migrations/*.sql
var migrations embed.FS

db, err := migrate.Open(ctx, path, sqlitekit.Config{}, migrate.Config{
    FS: migrations, Dir: "migrations", TableName: "app_schema_version",
})
```

---

## DSN spellings and modernc versions

Only the `_pragma=` spelling works on every modernc release. The mattn style
`?_journal_mode=WAL&_busy_timeout=5000` is silently ignored by modernc
v1.52.0 (the database keeps `journal_mode=delete` and `busy_timeout=0`) and
honored by v1.60.1, the version this module requires. The tests in
`sqlitekit_test.go` pin both behaviours down on the current driver.

---

## Not included yet

Deliberately left out:

- `_txlock=immediate` and other driver DSN options (`_time_format`, `_timezone`).
- Read/write pool split (one writer, many readers).
- Online backup and `VACUUM INTO` helpers.
- A test-helper subpackage (`sqlitetest`) wrapping `OpenMemory` with `tb.Cleanup`.

---

## Development

```sh
task test     # go test -race -count=1 ./...
task lint
```

## Related repositories

- [`restkit`](https://github.com/ralvarezdev/restkit) — companion Go kit.

## License

MIT. See [LICENSE](LICENSE).
