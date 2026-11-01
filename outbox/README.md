# outbox

Transactional outbox kit for Go: append events in the caller's transaction, publish them at
least once, in order per aggregate. Status: pre-release (Relay only; the job Queue is specified
in the design and deferred until a second consumer needs it).

```go
// Write: the event commits or rolls back with the state change.
err := tx.WithinTx(ctx, func(ctx context.Context) error {
    if err := repo.Save(ctx, order); err != nil {
        return err
    }
    e, err := outbox.NewEvent("order.placed", order.ID, payload, time.Now())
    if err != nil {
        return err
    }
    return writer.Append(ctx, e) // outbox.ErrNotInTx outside a transaction
})

// Publish: Run passes every Interval and prunes published events, until ctx ends.
relay := outbox.NewRelay(store, sink, outbox.RelayConfig{})
go relay.Run(ctx)
```

## Guarantees

- **At least once.** The `Sink` and consumers dedupe on `Event.ID`.
- **Ordered per aggregate.** Events of one `AggregateID` go out one at a time, in append order. A
  parked event still blocks its aggregate until an operator calls `RetryParked`.
- **Atomic with the change.** `Append` joins the ambient transaction.
- **Leases.** Several relays are safe (`FOR UPDATE SKIP LOCKED` in the Postgres adapter).
- **Transient failure** reschedules the event with exponential backoff and equal jitter;
  **`outbox.Permanent(err)`** is retried `ParkAfter` times, then parked.

## Packages

| Package | What |
|---|---|
| `outbox` | `Event`, ports (`Store`, `Writer`, `Sink`, `Transactor`), `Relay`, `Backoff`, `Permanent` |
| `outbox/postgres` | pgx adapter and embedded goose migration (`outbox_events`); wire `pgkit.Transactor` |
| `outbox/memory` | in-memory adapter that also stages and rolls back appends, for tests |
| `outbox/storetest` | conformance suite both adapters run; run it against your own `Store` |

Apply the migration with `go.ralvarez.dev/pgkit/migrate`:
`migrate.Config{FS: postgres.Migrations, Dir: postgres.MigrationsDir, TableName: postgres.SchemaVersionTable}`.
A consumer with its own table implements `Store` and `Writer` itself and runs `storetest.Run`.

## Development

```sh
task test     # go test -race -count=1 ./...  (the postgres package starts a container)
task check    # fmt, align, lint, scan
```

MIT. See [LICENSE](LICENSE).
