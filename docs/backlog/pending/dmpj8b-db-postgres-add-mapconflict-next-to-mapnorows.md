---
title: 'db/postgres: add MapConflict next to MapNoRows'
priority: p3
section: libs
topics:
    - postgres
---
`db/postgres` has `MapNoRows(err, notFound, op)` but no companion for the other
classification every pgx store hand-writes: a unique-constraint violation that
means a conflict.

Proposed:

    func MapConflict(err, conflict error, op string) error

- nil -> nil
- `IsUniqueViolation(err)` -> the caller's `conflict` sentinel (for example
  `reports.ErrConflict`)
- otherwise -> `fmt.Errorf("%s: %w", op, err)`

Motivation: ralvadocket maps restore conflicts by hand in `RestoreProject` and
`RestoreRepoRule`:

    case err != nil && pg.IsUniqueViolation(err):
        return reports.ErrConflict

Tests: nil, a real unique violation (two active rows behind a partial unique
index), and an unrelated error that keeps `op` and the cause.

Progress 2026-12-31: added `MapConflict` to `db/postgres/convert.go` with unit tests for nil, direct and wrapped unique violation, and unrelated error wrapping; README updated. A pgtest real-database unique-violation test remains optional follow-up.
