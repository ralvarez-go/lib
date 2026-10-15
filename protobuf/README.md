# protokit

Shared protobuf contract module for the ralvarezdev platform: the common value
types `<service>` repos and apps exchange — cursor pagination, error details,
money and calendar dates — kept in one reviewed place instead of drifting
across repos.

- **Proto module:** `proto/ralvarezdev/common/v1`, linted and versioned with Buf.
- **Go module:** `github.com/ralvarezdev/protokit`; generated Go is committed
  under `gen/go/`.

## Types

| Message | Use |
|---|---|
| `PageRequest` / `PageInfo` | Cursor pagination for any list RPC |
| `ErrorDetail` / `FieldViolation` | Machine-readable failure body across transports |
| `Money` | Exact decimal amount + ISO 4217 currency, never a float |
| `Date` | A calendar day with no time zone |

Instants use `google.protobuf.Timestamp`; spans use
`google.protobuf.Duration` — this module does not redefine them.

## Getting started

```sh
mise install
task proto:generate   # regenerate gen/go from proto/
task proto:lint
task test
```

## Usage

```go
import commonv1 "github.com/ralvarezdev/protokit/gen/go/ralvarezdev/common/v1"
```

Buf consumers can depend on `buf.build/ralvarezdev/protokit`.

See [AGENTS.md](AGENTS.md) for the full conventions.
