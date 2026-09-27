# termkit

Reusable terminal-UI primitives for Go CLIs: an adaptive color palette and
lipgloss styles, terminal/color capability detection, a generic table
descriptor + go-pretty renderer, and an output-capture buffer for rendering
command results inside a TUI.

## Why this is a separate repo

Palette, table rendering, and capability detection are presentation-only
concerns shared across CLIs: none of them should reimplement the same
alignment/coloring/sorting rules. Extracted from another repo so it can be
reused as a standalone module.

## API

Single package `termkit`.

| API | Owns |
|---|---|
| `ColorAccent`, `ColorDanger`, `ColorWarning`, `ColorMuted` | adaptive palette (light/dark) |
| `TitleStyle`, `AccentStyle`, `ErrorStyle`, `WarningStyle`, `MutedStyle` | shared lipgloss styles |
| `IsTTY`, `ColorEnabled(mode, noColor, forceColor)` | terminal/color capability |
| `Table[T]`, `Sort`, `Rows`, `WriteTable`, `SortRows` | generic table descriptor + renderer |
| `Data`, `Capture` | capturing tables/messages for a TUI consumer |

## Usage

```go
type Project struct{ ID int; Name string }

var projectTable = termkit.Table[Project]{
    Headers: []string{"ID", "Name"},
    Row:     func(p Project) []any { return []any{p.ID, p.Name} },
}

color := termkit.ColorEnabled("auto", false, false)
rows := termkit.Rows(projects, projectTable)
termkit.WriteTable(os.Stdout, projectTable.Headers, rows, color, projectTable.Sort)
```

`WriteTable` right-aligns numeric/duration columns, colorizes known status
keywords when color is on, and honors an optional `Sort`. `SortRows` applies
the same ordering for non-text consumers (e.g. a TUI table widget).
`Capture` records tables and messages instead of writing them, so a caller
can render command results natively.

## Versioning

Pre-1.0 (`v0.x`): the API may change between minor versions.
