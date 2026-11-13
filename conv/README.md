# conv

The domain-agnostic conversions the house services would otherwise copy: slice maps, optional
pointers, saturating narrowing, and date/decimal parsing.

It is the one vocabulary module with a third-party dependency (`shopspring/decimal`), which is why
`task stdlib:check` exempts it — the rest of the vocabulary (`errkind`, `service`, `tick`,
`resilience`) stays on the standard library.

## What it provides

- `MapSlice`, `Deref`, `DerefString` — the slice and pointer helpers.
- `BoolPtr`, `TimePtr`, `DatePtr`, `DecimalPtr`, `OptString`, `OptDecimal`, `ParseDatePtr` —
  pointer and optional shapes for a value that crosses a JSON or SQL boundary.
- `ParseDate`, `FormatDate`, `ParseDecimal` — the date and decimal codecs.
- `SatInt32`, `SatUint32` — saturating narrowing, so a page size or batch limit handed to an `int32`
  field needs no `//nolint:gosec`.

## Usage

```go
page := conv.SatInt32(req.PerPage)
ids := conv.MapSlice(rows, func(r Row) string { return r.ID })
label := conv.DerefString(row.Label, "—")
```

`errkind` owns the error vocabulary; `conv` owns the value conversions.
