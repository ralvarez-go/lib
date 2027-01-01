# term

Reusable terminal-UI primitives for Go CLIs: an adaptive color palette and
lipgloss styles, terminal/color capability detection, a generic table
descriptor + go-pretty renderer, and an output-capture buffer for rendering
command results inside a TUI.

Theme, table rendering, and capability detection are presentation-only concerns shared across CLIs, so none of them should reimplement the same alignment/coloring/sorting rules. The module was extracted from another repo to be reused standalone.

---

## API

Root package `term`, plus subpackages listed below.

- **`Theme`, `TokyoNight`, `Catppuccin`, `ThemeFor`, `Themes`, `Theme.OrDefault`, `AdaptiveHex`** — named adaptive themes (light/dark), passed as a value
- **`Theme.TitleStyle`…`MutedStyle`, `Theme.SuccessMark`…`ArrowMark`, `Theme.Divider`/`WriteHeader`** — the theme's styles, status marks, and rules
- **`IsTTY`, `ColorMode`/`ParseColorMode`, `ColorEnabled(mode, noColor, forceColor)`, `Capability.Theme`, `Capability.Paint`/`Accent`/`Muted`/`Bold`/`Success`/`Warning`/`Danger`** — terminal/color capability and theme-aware text painting
- **`IsNarrow`/`NarrowWidth`, `StripANSI`, `Width`, `PadRight`/`PadLeft`, `Truncate`, `Wrap`, `MaxWidth`** — ANSI-aware text helpers and the narrow-layout threshold
- **`KeyMap`, `Label`, `BindingKeys`** — rebindable keys and their compact labels
- **`Table[T]`, `TableLayout`, `Sort`, `Rows`, `WriteTable`, `SortRows`, `MatchHeader`/`ColumnIndex`** — generic table descriptor + renderer
- **`Status`, `Theme.StatusColor`, `RegisterStatus`** — the status-keyword vocabulary a rendered table colorizes
- **`Data`, `Capture`, `Panel`** — capturing tables/panels/messages for a TUI consumer
- **`chart.Chart`, `chart.Series`, `chart.BarChart`/`chart.Bar`, `chart.Spark`, `chart.Plain` (`chart.Bars`/`chart.Sparkline` wrap the descriptors)** — chart descriptors + renderers (`chart` subpackage)
- **`form.FieldsFromCommand`, `form.FieldsFromArgs`, `form.Options`, `form.Kind`, `form.ValidateScalar`** — typed parameter forms (bool/enum/date/numeric/file/text area/note) built from a cobra command (`form` subpackage)
- **`huh.New`** — renders term fields with charmbracelet/huh (`huh` subpackage)
- **`session.New`, `session.RunFunc`, `session.Model.Run(ctx, accessible)`, `term.FieldError`/`NewFieldError`** — the shared picker → form → result shell over a cobra tree (`session` subpackage)
- **`Progress`, `ProgressFunc`, `WithProgress`/`ProgressFromContext`** — how a long-running command reports progress to a session
- **`markdown.Render`** — renders Markdown to ANSI for help/about text, styled from the active palette (`markdown` subpackage)
- **`dates.Parse`, `dates.ParseAny`, `dates.Format`, `dates.Unit`, `dates.Layout`, `dates.ErrInvalidDate`, `dates.ErrEmptyDate`** — absolute + relative date parsing (`dates` subpackage)
- **`history.Open`, `history.DefaultPath`** — optional JSON store for `session.History` (`history` subpackage)
- **`prefs.Open`, `prefs.DefaultPath`** — optional file store for the session's theme and prefilled field values (`prefs` subpackage)

- **`cli`** — cobra plumbing shared by term-based CLIs: the root command and exit-code table (`NewRoot`, `Run`, `Main`, `ExitCode`/`ExitCodeWith`, `UsageError`, `ErrInterrupted`), the build-version flag (`VersionString`, `SetupVersion`), and the `--output`/`-o` flag with the formatter a command renders through (`cli` subpackage)
- **`output`** — renders a command's result as a terminal table (optionally with a chart) or a json/yaml/csv stream, and records a run for an interactive session (`output` subpackage)

---

## Usage

```go
type Project struct{ ID int; Name string }

var projectTable = term.Table[Project]{
    Headers: []string{"ID", "Name"},
    Row:     func(p Project) []any { return []any{p.ID, p.Name} },
}

color := term.ColorEnabled(term.ColorAuto, false, false)
rows := term.Rows(projects, projectTable)
term.WriteTable(os.Stdout, projectTable.Headers, rows, color, projectTable.Sort, term.TokyoNight)
```

`WriteTable` right-aligns numeric/duration columns, colorizes known status
keywords (see `Status`/`RegisterStatus`) when color is on, and honors an
optional `Sort`. `SortRows` applies the same ordering for non-text consumers
(e.g. a TUI table widget).
`Capture` records tables, panels, and messages instead of writing them, so a
caller can render command results natively. `ResultView` pages through them:
`Tab` switches between tables and `Panel`s (e.g. a chart) when a run captures
more than one; `s` sorts a table by cycling its columns (ascending, then
descending) and `/` narrows its rows to the ones containing what you type.

---

## Charts

Charts live in the `term/chart` subpackage so CLIs that don't chart never
compile the charting libraries. Renderers draw in the capability's `Theme`, so a
different theme recolors charts too, and the same descriptor serves both paths:
ntcharts for an art-capable terminal, asciigraph for pipes/CI.

```go
cap := term.NewCapability(term.ColorEnabled(term.ColorAuto, noColor, forceColor))

c := chart.Chart{
    Title: "Net worth",
    Series: []chart.Series{
        {Name: "assets", Values: []float64{10, 12, 11, 15, 18}},
        {Name: "liabilities", Values: []float64{4, 5, 5, 6, 6}},
    },
}

if line := c.Line(cap.Width, 12, cap); line != "" {
    fmt.Println(line)
} else {
    fmt.Println(c.Plain(cap.Width, cap)) // non-art fallback
}

fmt.Println(chart.BarChart{Title: "Spend", Bars: []chart.Bar{{Label: "Jan", Value: 10}}}.Render(40, 10, cap))
fmt.Println(chart.Spark{Values: []float64{1, 3, 2, 5, 4}}.Render(30, cap))
```

See `docs/designs/2026-09-28-charts-scope.md` for the design and out-of-scope items.

---

## Forms and dates

`term/form` builds an interactive parameter form from a cobra command,
inferring a kind per flag — bool toggle, enum select, date, numeric, or text —
instead of treating every flag as free text. Date fields use `term/dates`,
which parses many absolute formats plus relative expressions (`-1m`, `+2w`,
`start of month`, `last friday`) and resolves them to `YYYY-MM-DD` when the
form runs the command. See `docs/designs/2026-09-28-form-scope.md`; it also lists the per-CLI
copies of this code that still need migrating.

---

## Session

`term/session` is the shared interactive shell over a cobra tree: a
`bubbles/list` picker (filter with `/`), a `huh` form built from the selected
command's flags, a captured in-process run, and `ResultView` paging for the
tables and charts it produces. Consumers supply the root command, a runnable
predicate, and a `RunFunc`. A `RunFunc` may return a `term.FieldError` to put
a validation failure back on the form field, with the entered values kept;
`term/history` optionally persists the recent-command list between runs,
`Config.Prefill` and `Config.Theme` remember field values and the chosen palette
(see `term/prefs`), and `Config.Help` adds Markdown above the `?` overlay's
key table. See
`docs/designs/2026-09-28-session-scope.md` for the API and the work still open.

Keys (`term.KeyMap`) and session/form behavior are plain-struct
configuration; `term/settings` optionally loads them from any `Unmarshaler`
(such as `*koanf.Koanf`).

---

## Versioning

Pre-1.0 (`v0.x`): the API may change between minor versions.

## License

MIT. See [LICENSE](LICENSE).
