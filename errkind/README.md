# errkind

The transport-neutral error vocabulary shared by the house Go services: one `Kind` set and one
`Error` shape that each transport maps once, through its own adapter.

A domain classifies its failures once (`domain.ErrNotFound -> KindNotFound`), and each transport
renders the same typed error: an HTTP status for REST, a `codes.Code` table in `rpc/grpc`, a safe
message for an MCP tool error. The vocabulary is stdlib-only and imports no HTTP, gRPC or MCP
framework.

## What it provides

- **`Kind`** and its `Class`: the neutral name, the REST status, the default message and whether a
  read-only caller may retry (`Kind.Retryable`).
- **`Issue`** / **`Severity`**: the neutral validation finding that a domain issue type, a
  problem+json `FieldError` and a protovalidate `BadRequest` all reduce to.
- **`Error`** and its sentinels (`ErrNotFound`, `ErrConflict`, …), with `errors.Is`/`errors.As`
  support.
- **`Classifier`**: maps domain sentinels and issue carriers into the vocabulary
  (`NewClassifier(Rule{Is: domain.ErrNotFound, Kind: KindNotFound}).Wrap`), and `KindOf`/`IssuesOf`
  to read it back.

## Usage

```go
classify := errkind.NewClassifier(
	errkind.Rule{Is: movement.ErrNotFound, Kind: errkind.KindNotFound},
	errkind.Rule{Is: movement.ErrVersionConflict, Kind: errkind.KindConflict},
)

err := classify.Wrap(store.Get(ctx, id)) // *errkind.Error when classified

if kind, ok := errkind.KindOf(err); ok && kind == errkind.KindNotFound {
	// the REST transport: ginkit.AbortKind(c, err)
}
```

The transport tables live with the transports; `errkind` owns only the vocabulary they key on.
The domain-agnostic conversions live in [`conv`](../conv).
