# postgres

Small helpers for Go services built on [pgx](https://github.com/jackc/pgx):
value conversions for sqlc-style nullable types, and a Postgres test container
helper.

---

## Packages

- **`postgres` (root)** — conversion helpers, `RunInTx` (pgx) and `RunInSQLTx` (`database/sql`): commit, or roll back on error or panic, even after the context is cancelled; nullable-value helpers (`OptText`, `TextPtr`, `Timestamptz`, `OptTimestamptz`, `TimePtr`) and typed-UUID helpers (`UUIDOf`, `OptUUIDOf`, `UUIDPtr`); `MapErr` classifies a driver error into a [errkind](https://github.com/ralvarezdev/errkind) kind (`ErrNoRows` -> `KindNotFound`, unique violation -> `KindConflict`); depends on pgx, errkind and shopspring/decimal only, never testcontainers
- **`postgres`** — SQLSTATE classification: `HasCode`, `IsUniqueViolation`, `IsForeignKeyViolation` and the `UniqueViolation`, `ForeignKeyViolation`, `RestrictViolation`, `LockNotAvailable` codes, over `errors.As` on `*pgconn.PgError`
- **`migrate`** — embedded goose migrations per module (`Up`, `Down`, `Version`, `Status`, `UpDSN`) with its own version table, so several modules can migrate one database; the only package importing goose
- **`idempotency`** — Postgres store for `Idempotency-Key`: `Reserve` / `Complete` / `Release` with fenced claims, takeover of abandoned pending claims, `RunCleanup`; create the table with the embedded goose migration (`idempotency.Migrations`, run through `migrate`) or apply `idempotency.Schema` yourself
- **`metrics`** — the pool's statistics as Prometheus metrics (`Register(reg, pool, labels)`): the `db_pool_*` gauges and counters, read from one snapshot per scrape; the only package importing the Prometheus client
- **`pgtest`** — throwaway Postgres container for integration tests (`StartContainer`, `NewPool` and `NewDB` per test, `Start` for a shared `TestMain` container, `Extensions` for images like timescaledb); the only package importing testcontainers

---

## Root package

```go
func Text(s string) pgtype.Text
func UUID(s string) pgtype.UUID                 // "" or malformed -> Valid: false
func UUIDString(u pgtype.UUID) string           // invalid -> ""
func OptUUID(s *string) pgtype.UUID             // nil -> Valid: false
func UUIDOf[T ~[16]byte](u T) pgtype.UUID       // typed UUID (e.g. google/uuid.UUID) -> valid pgtype.UUID, no uuid import
func OptUUIDOf[T ~[16]byte](u *T) pgtype.UUID   // nil -> Valid: false
func UUIDPtr[T ~[16]byte](u pgtype.UUID) *T     // invalid -> nil; UUIDPtr[uuid.UUID](u)
func NullDecimal(d decimal.Decimal) decimal.NullDecimal // zero -> NULL
func MapNoRows(err, notFound error, op string) error    // pgx.ErrNoRows -> notFound, else wrap with op
func MapConflict(err, conflict error, op string) error  // unique violation -> conflict, else wrap with op
func MapErr(err error, op string) error                 // pgx.ErrNoRows -> errkind kind NotFound, unique violation -> Conflict, else wrap with op
func MapRows[S, T any](rows []S, fn func(S) T) []T
```

Transactions:

```go
err := postgres.RunInTx(ctx, pool, func(tx pgx.Tx) error { ... })        // *pgxpool.Pool, *pgx.Conn
err := postgres.RunInSQLTx(ctx, db, func(tx *sql.Tx) error { ... })      // *sql.DB, *sql.Conn
```

### Pool, replica and bulk-write helpers

```go
pool, err := postgres.OpenPool(ctx, postgres.PoolConfig{
    DSN:                    dsn,
    MaxConns:               25,
    QueryExecMode:          pgx.QueryExecModeExec, // behind transaction-mode PgBouncer; default keeps cache_statement
    StatementCacheCapacity: 512,                   // optional; zero keeps pgx's default
})

reads, err := postgres.OpenReadPool(ctx, postgres.ReadPoolConfig{
    Primary: pool,
    Replica: postgres.PoolConfig{DSN: replicaDSN, MaxConns: 10},
    MaxLag:  5 * time.Second,
    // Lag: nil uses ReplicaLag; a custom hook can measure primary/replica LSN
    // distance. Read falls back to Primary when the hook errors or lag exceeds MaxLag.
})
defer reads.Close() // closes the replica pool; Primary stays owned by the caller
q := reads.Read(ctx) // replica when healthy and within budget, otherwise primary
w := reads.Primary() // writes and read-after-write paths always go here

n, err := postgres.CopyRows(ctx, pool, pgx.Identifier{"events"}, []string{"id", "payload"}, rows, 1000,
    func(r Event) ([]any, error) { return []any{r.ID, r.Payload}, nil })
```

`CopyRows` chunks `pgx.CopyFrom` into separate COPY statements (`batchSize` zero uses `DefaultCopyBatchSize = 1000`); each batch commits independently unless wrapped in a transaction. COPY fires triggers but cannot express `ON CONFLICT`, `RETURNING` or `WHERE` - use `INSERT ... ON CONFLICT`, `UNNEST` or `pgx.Batch` when those are needed.

## postgres

```go
if postgres.IsUniqueViolation(err) { return ErrAlreadyExists }
if postgres.HasCode(err, postgres.LockNotAvailable) { /* retry */ }
```

## pgtest

```go
type Config struct {
    Image          string        // default "postgres:18-alpine"; any Postgres image, digest-pinned works
    Database       string        // default "test"
    User           string        // default "test"
    Password       string        // default "test"
    Extensions     []string      // CREATE EXTENSION IF NOT EXISTS ... before Migrate, e.g. "timescaledb"
    Migrate        func(ctx context.Context, dsn string) error // optional
    StartupTimeout time.Duration // default 30s
}

func StartContainer(tb testing.TB, cfg Config) (dsn string)
func NewPool(tb testing.TB, cfg Config) *pgxpool.Pool
func NewDB(tb testing.TB, cfg Config) *sql.DB   // database/sql over pgx
```

These skip in `-short` mode or when Docker is unavailable, and tear down via
`tb.Cleanup`.

```go
pool := pgtest.NewPool(t, pgtest.Config{
    Migrate: func(ctx context.Context, dsn string) error { return db.Migrate(ctx, dsn) },
})
```

---

## Development

```
task test     # go test -race -count=1 ./... (pgtest needs Docker)
task lint
```

## Related repositories

- [`rest`](https://github.com/ralvarezdev/rest) — companion Go kit.

## License

MIT. See [LICENSE](LICENSE).
