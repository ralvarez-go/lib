# pgkit

Small helpers for Go services built on [pgx](https://github.com/jackc/pgx):
value conversions for sqlc-style nullable types, and a Postgres test container
helper.

## Packages

| Package | Owns |
|---|---|
| `pgkit` (root) | conversion helpers; depends on pgx and shopspring/decimal only, never testcontainers |
| `pgtest` | throwaway Postgres container for integration tests; the only package importing testcontainers |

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
