# pgkit

Small helpers for Go services built on [pgx](https://github.com/jackc/pgx):
value conversions for sqlc-style nullable types, and a Postgres test container
helper.

## Packages

| Package | Owns |
|---|---|
| `pgkit` (root) | conversion helpers and `RunInTx` (commit, or roll back on error or panic, even after the context is cancelled), nullable-value helpers (`OptText`, `TextPtr`, `Timestamptz`, `OptTimestamptz`, `TimePtr`); depends on pgx and shopspring/decimal only, never testcontainers |
| `migrate` | embedded goose migrations per module (`Up`, `Down`, `Version`, `Status`, `UpDSN`) with its own version table, so several modules can migrate one database; the only package importing goose |
| `idempotency` | Postgres store for `Idempotency-Key`: `Reserve` / `Complete` / `Release` with fenced claims, takeover of abandoned pending claims, `RunCleanup`; create the table with the embedded goose migration (`idempotency.Migrations`, run through `migrate`) or apply `idempotency.Schema` yourself |
| `pgtest` | throwaway Postgres container for integration tests (`StartContainer` per test, `Start` for a shared `TestMain` container); the only package importing testcontainers |

## pgkit

```go
func Text(s string) pgtype.Text
func UUID(s string) pgtype.UUID                 // "" or malformed -> Valid: false
func UUIDString(u pgtype.UUID) string           // invalid -> ""
func OptUUID(s *string) pgtype.UUID             // nil -> Valid: false
func NullDecimal(d decimal.Decimal) decimal.NullDecimal // zero -> NULL
func MapNoRows(err, notFound error, op string) error    // pgx.ErrNoRows -> notFound, else wrap with op
func MapRows[S, T any](rows []S, fn func(S) T) []T
```

## pgtest

```go
type Config struct {
    Image          string        // required, any Postgres image
    Database       string        // default "test"
    User           string        // default "test"
    Password       string        // default "test"
    Migrate        func(ctx context.Context, dsn string) error // optional
    StartupTimeout time.Duration // default 30s
}

func StartContainer(tb testing.TB, cfg Config) (dsn string)
func NewPool(tb testing.TB, cfg Config) *pgxpool.Pool
```

Both skip in `-short` mode or when Docker is unavailable, and tear down via
`tb.Cleanup`.

```go
pool := pgtest.NewPool(t, pgtest.Config{
    Image:   "postgres:18-alpine",
    Migrate: func(ctx context.Context, dsn string) error { return db.Migrate(ctx, dsn) },
})
```

## Development

```
task test     # go test -race -count=1 ./... (pgtest needs Docker)
task lint
```
