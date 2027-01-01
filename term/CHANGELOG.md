# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed
- **Breaking:** `settings.Load` now accepts a `settings.Unmarshaler` interface
  (`Unmarshal(key string, out any) error`, satisfied directly by `*koanf.Koanf`)
  instead of `*viper.Viper`. `github.com/spf13/viper` is removed from `go.mod`.

## [0.74.1] - 2026-12-15
### Changed
- `history` and `prefs` save through `go.ralva.dev/lib/fileio.WriteFileAtomic`, adding file and
  directory fsync while keeping the store file private to the user (0600); the module now requires
  `fileio` v0.1.0.

### Fixed
- The default `cli.Printer` unsupported `--output` error is a `UsageError`, so a bad format exits
  with the usage code (2) instead of the generic failure code (1).

## [0.74.0] - 2026-11-22
### Added
- **`cli.WithSignals`**: a `Run` option that runs the command tree under a context canceled by the
  given signals (`os.Interrupt` and `SIGTERM` by default), so a command honoring `cmd.Context()` stops
  on Ctrl+C. When a signal ended the run, `Run` returns `ExitInterrupt` and prints nothing, whatever
  the command returned while it unwound. `rsk` drops its own `execute` for it.
### Changed
- `cli.ErrInterrupted` is now `lifecycle.ErrInterrupted` (same text), so the cause of a `NotifyContext`
  context and an error that wraps either one match both.
### Fixed
- `go.mod` now requires `go.ralva.dev/lib/errkind`, which `term/cli` has imported since 0.71.0 without
  declaring it, and `go.ralva.dev/lib/lifecycle`. A consumer outside this workspace no longer needs to
  require `errkind` itself for `term/cli` to build.
## [0.73.0] - 2026-11-21
### Added
- **`cli.WithClassifier`**: a `Run` option that wraps the error a command returns before it is
  printed and mapped, so a library that classifies its own domain sentinels passes its `Classify`
  function instead of keeping a second exit-code switch. `rdk` adopts it with `backlog.Classify`.
## [0.72.0] - 2026-11-21
### Added
- **`cli.ExitCoder`**: an error that names its own exit code, so a command can map a failure the
  `errkind` vocabulary does not cover (a commit that could not be made, a lock that is held) without
  reimplementing the table. `ExitCodeWith` checks it after `UsageError` and before `errkind.Kind`.
## [0.71.0] - 2026-11-21
### Added
- **`term/cli` root scaffold**: `NewRoot`, `Run`, `Main`, `ExitCode`/`ExitCodeWith` over
  `errkind.Kind`, `UsageError`, `ErrInterrupted`, and `VersionString`/`SetupVersion`, which fill the
  fields ldflags left at their default from `debug.ReadBuildInfo`. The four binaries that each
  carried a copy of this (rdk, rsk, gym, ralvafi) can share one root and one exit-code table.
  `UsageError`, `ExitCode` and `ErrInterrupted` are new; `NewRoot` also maps a flag-parsing failure
  and an unknown subcommand to the usage code.

## [0.70.3] - 2026-11-21
### Changed
- `term/result.go`, `term/huh/huhform.go` and `term/output/output.go` are split on their seams (661,
  532 and 381 lines): the result view into model/key/filter/sort/view files, the huh form into
  build/argv files, and the formatter into format/construction/writing files. `term/session`'s
  remaining screen handlers are one file per screen. No API change: `go doc -all` for `term`,
  `term/session`, `term/huh` and `term/output` is byte-identical before and after.

## [0.70.2] - 2026-11-21
### Changed
- `term/session` and `term/form` are split across files on their seams instead of one file per package
  (1,391 and 1,074 lines). `session.New` went from 98 lines to 37 through `Config.defaults` and
  `Config.picker`. No API change: `go doc -all` for both packages is byte-identical before and after.

## [0.70.1] - 2026-11-21
### Changed
- `term/settings` and `term/prefs` state the split in their package docs: settings reads declarative
  config through viper and never writes; prefs stores what the user chose at the prompt. No API
  change.

## [0.70.0] - 2026-11-21

### Added
- **`term/result`**: the captured-result model — `Result`, `Capture`, `Data`, `Panel`, `RowAction`,
  `RowActionMsg` — with the `Capture` methods and its tests. It imports only the standard library, so
  a renderer that builds tables, panels and captures no longer compiles the root's cobra and
  bubbletea surface.

### Changed
- The root aliases those types, so `term.Capture`, `term.Result` and the rest keep working unchanged.
- `term/output` imports `term/result` and `term/format`; it no longer imports the root. Its remaining
  bubbletea comes from `term/chart` through `ntcharts`, not from this package.

## [0.69.1] - 2026-11-21

### Changed
- The subpackages reach the formatting API through `term/format` instead of the root, so `chart`,
  `markdown`, `datepicker`, `history`, `prefs` and `format` no longer compile the root's cobra and
  bubbletea surface. `output`, `cli`, `form`, `huh`, `session` and `settings` still import the root
  for the interactive types they genuinely use. No API change.

## [0.69.0] - 2026-11-21

### Added
- **`term/format`**, the formatting half of the root package: tables (`Rows`, `WriteTable`,
  `WriteTableStyled`, `SortRows`, `MatchHeader`, `ColumnIndex`), text (`Width`, `Wrap`, `Truncate`,
  `PadLeft`, `PadRight`, `MaxWidth`, `IsNarrow`, `NarrowWidth`), themes (`Theme`, `TokyoNight`,
  `Catppuccin`, `ThemeFor`, `Themes`), banners, status keywords, capability detection and
  `StripANSI`. It imports the standard library, lipgloss, `charmbracelet/x/{ansi,term}` and
  go-pretty — no cobra, bubbletea, huh, glamour, ntcharts or viper.
- `format.CompareCells` and `format.CellKey`: the comparator the result view and the tables share.

### Changed
- The root forwards its formatting API to `term/format` with type aliases and shims, so no consumer
  import or call changes. Removing the shim is the next, breaking step
  ([design](../docs/designs/2026-11-21-term-format-split.md)).
- `session.storedTheme` names its results.

## [0.68.0] - 2026-11-13

## [0.67.0] - 2026-11-07

### Changed
- **Breaking:** the module path is `go.ralva.dev/termkit` (was `go.ralvarez.dev/termkit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- The backlog is one file per item now: `docs/backlog/project.md` plus one file per item under `pending/`, `active/`, `done/` and `archive/`, with the item id in the filename. `docs-architect` 1.1.0 documents both layouts (this one and the list). Documentation only: no runtime change.

## [0.66.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/termkit` (was `github.com/ralvarezdev/termkit`); every import changes. Minor bump.

## [0.65.4] - 2026-10-19

### Deprecated

- `PadLeft`, `PadRight`, `MaxWidth`, `Wrap`, `MatchHeader` and `SelectAligns`: no
  caller in the workspace. Use `lipgloss.Width`, `ansi.Wordwrap`, `ColumnIndex`
  and the `SelectAlign` constants. Removal in the next major.

## [0.65.3] - 2026-10-13

- No functional changes.

## [0.65.2] - 2026-10-13

### Changed

- Restore SelectAligns, FromFlag and IsSecretName

## [0.65.1] - 2026-10-13

- No functional changes.

## [0.65.0] - 2026-10-01

### Added

- `huhform`: Make a confirm's toggle alignment an option

## [0.64.1] - 2026-09-30

### Changed

- Require Go 1.27.1

## [0.64.0] - 2026-09-30

### Added

- `output`: Add SetCaptureTitle for rows-based captures

## [0.63.0] - 2026-09-30

### Added

- `output`: Let a table set the captured result's title

### Fixed

- `output`: Remove duplicated Table.Row/ID fields

## [0.62.0] - 2026-09-30

### Added

- `cli`: Add DefaultFormat and dedupe completion names
- `output`: Honor per-table layout and record JSON under a capture

## [0.61.0] - 2026-09-30

### Added

- `output`: Let a formatter choose the table layout

## [0.60.0] - 2026-09-30

### Added

- `cli`: Support persistent flags, config defaults and custom formats

## [0.59.0] - 2026-09-30

### Added

- `cli`: Add the shared --output flag and formatter plumbing

## [0.58.0] - 2026-09-30

### Added

- `chart`: Downsample series longer than the plot

## [0.57.0] - 2026-09-29

### Added

- `session`: List subcommands of runnable commands

## [0.56.0] - 2026-09-29

### Added

- `chart`: Stretch short line charts to full width

## [0.55.0] - 2026-09-29

### Added

- `output`: Add RenderRowsWith for row-action row sets

## [0.54.0] - 2026-09-29

### Added

- `dates`: Add week and window helpers

## [0.53.3] - 2026-09-29

### Added

- `session`: Add MarkArgs for form-prefill row actions

## [0.53.2] - 2026-09-29

### Changed

- `confirm`: Take interactive as a parameter

## [0.53.1] - 2026-09-29

### Fixed

- `session`: Inherit value flags written as --flag value

## [0.53.0] - 2026-09-29

### Added

- Add a shared Confirm helper
- `output`: Add an Options struct for New
- `output`: Add theme and chart-size options
- `session`: Add row-action scope and inherited flags

## [0.52.1] - 2026-09-29

### Changed

- Require x/net v0.55.0

## [0.52.0] - 2026-09-29

### Added

- Add output formatter and row actions

## [0.51.0] - 2026-09-29

### Added

- `session`: Show a failed run's partial output instead of only a toast

## [0.50.0] - 2026-09-29

### Added

- `form,termkit`: Add KindDateTime, IsDumbTerminal, and ResetFlagsFor

## [0.49.0] - 2026-09-29

### Added

- `session,form`: Pass capture raw output and exclude flags from forms

## [0.48.1] - 2026-09-29

### Fixed

- `session`: Keep the result's source when a row action is canceled

## [0.48.0] - 2026-09-29

### Added

- `session`: Pass the source run into row-action resolvers

## [0.47.0] - 2026-09-29

### Added

- `session`: Dispatch result row actions

## [0.46.2] - 2026-09-29

### Fixed

- `session`: Forward picker messages to the list so filtering works

## [0.46.1] - 2026-09-29

### Fixed

- `session`: Follow huh's async form messages so forms complete

## [0.46.0] - 2026-09-29

### Added

- `chart`: Add BarChart and Spark descriptors

## [0.45.0] - 2026-09-29

### Changed

- `theme`: Pass a Theme value instead of global palette state

## [0.44.0] - 2026-09-29

### Added

- `form`: Add multi-select fields

## [0.43.0] - 2026-09-29

### Added

- `form`: Add text-area and note fields

## [0.42.0] - 2026-09-29

### Added

- `form`: Split forms into wizard steps

## [0.41.0] - 2026-09-29

### Added

- `form`: Add autocomplete suggestions

## [0.40.0] - 2026-09-29

### Changed

- `capability`: Take a typed ColorMode

## [0.39.0] - 2026-09-29

### Changed

- `table`: Switch to a TableLayout enum

## [0.38.0] - 2026-09-29

### Added

- `session`: Persist theme and prefills

## [0.37.0] - 2026-09-29

### Added

- `form`: Add a file-picker field kind

## [0.36.0] - 2026-09-29

### Added

- `session`: Add context-carried progress

## [0.35.0] - 2026-09-29

### Added

- Round out enums and shared api helpers

## [0.34.0] - 2026-09-29

### Added

- Share the status vocabulary and api helpers

## [0.33.0] - 2026-09-29

### Added

- `session`: Page long pickers with termkit keys

## [0.32.0] - 2026-09-29

### Added

- `session`: Render the ? overlay as Markdown

## [0.31.0] - 2026-09-29

### Added

- `session`: Show cobra groups as picker headers

## [0.30.0] - 2026-09-29

### Added

- `result`: Filter result tables with the / key

## [0.29.0] - 2026-09-29

### Added

- `session`: Show run status as toasts

## [0.28.0] - 2026-09-28

### Added

- Collapse hints on narrow terminals

## [0.27.0] - 2026-09-28

### Added

- `result`: Sort result tables with the s key

## [0.26.0] - 2026-09-28

### Added

- `keys`: Map huh select paging keys

## [0.25.0] - 2026-09-28

### Added

- `keys`: Make the picker's list keys rebindable

## [0.24.0] - 2026-09-28

### Added

- `history`: Add a JSON-backed history store

## [0.23.0] - 2026-09-28

### Added

- `session`: Reopen form on field errors

## [0.22.0] - 2026-09-28

### Added

- Load termkit settings from viper in an optional config package

## [0.21.0] - 2026-09-28

### Added

- Make keys and session/form behavior configurable

## [0.20.0] - 2026-09-28

### Added

- Reopen the last command from the session picker

## [0.19.1] - 2026-09-28

### Fixed

- Let an optional enum stay unset in the huh form

## [0.19.0] - 2026-09-28

### Added

- Collect positional arguments in the session form

## [0.18.0] - 2026-09-28

### Added

- Theme forms from the palette, mask secrets, filter long enums

## [0.17.0] - 2026-09-28

### Added

- Float recently used commands to the top of the session picker

## [0.16.0] - 2026-09-28

### Added

- Confirm destructive commands before the session runs them

## [0.15.0] - 2026-09-28

### Added

- Order the session picker by cobra groups and collapse single-child groups

### Changed

- Add SectionHeaderStyle and move root tests to an external package

## [0.14.0] - 2026-09-28

### Changed

- Harden termkit after the go-architect audit

## [0.13.0] - 2026-09-28

### Added

- Add the shared interactive session

## [0.12.0] - 2026-09-28

### Added

- Add a huh-backed form renderer

## [0.11.3] - 2026-09-28

### Changed

- Drop the default "> " prompt from form inputs

## [0.11.2] - 2026-09-28

### Fixed

- Build an input for bool fields, polish form layout

## [0.11.1] - 2026-09-28

### Fixed

- Handle an empty field set in form.Model

## [0.11.0] - 2026-09-28

### Added

- Add typed forms and relative date parsing

## [0.10.0] - 2026-09-28

### Added

- Page tables and panels in ResultView

## [0.9.0] - 2026-09-28

### Added

- Add chart subpackage (ntcharts, asciigraph)

### Changed

- Require Go 1.27.1

## [0.8.0] - 2026-09-28

### Added

- Add row actions to ResultView

## [0.7.3] - 2026-09-28

### Added

- Add Raw payload support to Capture

## [0.7.2] - 2026-09-27

### Fixed

- Sort duration/numeric columns by value, and fix a dead sort feature

## [0.7.1] - 2026-09-27

### Fixed

- Strip ANSI from table/header content before bubbles/table renders it

## [0.7.0] - 2026-09-27

### Added

- Support multiple tables per result, add cobra view/capture helpers

## [0.6.0] - 2026-09-27

### Added

- Add a headerless table mode

## [0.5.1] - 2026-09-27

### Fixed

- Derive table header/cell colors from the active Palette

## [0.5.0] - 2026-09-27

### Added

- Add selectable color palettes, default to Tokyo Night

## [0.4.0] - 2026-09-27

### Added

- Add a scrollable result view with table and raw content modes

## [0.3.0] - 2026-09-27

### Added

- Add Capability, Banner, and section/marks primitives

## [0.2.1] - 2026-09-27

### Fixed

- Don't stretch table columns to the terminal width

## [0.2.0] - 2026-09-27

### Added

- Add semantic styles, ANSI-aware text helpers, borderless tables

## [0.1.0] - 2026-09-27

### Added

- Initial termkit module

[Unreleased]: https://github.com/ralvarezdev/termkit/compare/v0.65.4...HEAD
[0.1.0]: https://github.com/ralvarezdev/termkit/releases/tag/v0.1.0
[0.2.0]: https://github.com/ralvarezdev/termkit/compare/v0.1.0...v0.2.0
[0.2.1]: https://github.com/ralvarezdev/termkit/compare/v0.2.0...v0.2.1
[0.3.0]: https://github.com/ralvarezdev/termkit/compare/v0.2.1...v0.3.0
[0.4.0]: https://github.com/ralvarezdev/termkit/compare/v0.3.0...v0.4.0
[0.5.0]: https://github.com/ralvarezdev/termkit/compare/v0.4.0...v0.5.0
[0.5.1]: https://github.com/ralvarezdev/termkit/compare/v0.5.0...v0.5.1
[0.6.0]: https://github.com/ralvarezdev/termkit/compare/v0.5.1...v0.6.0
[0.7.0]: https://github.com/ralvarezdev/termkit/compare/v0.6.0...v0.7.0
[0.7.1]: https://github.com/ralvarezdev/termkit/compare/v0.7.0...v0.7.1
[0.7.2]: https://github.com/ralvarezdev/termkit/compare/v0.7.1...v0.7.2
[0.7.3]: https://github.com/ralvarezdev/termkit/compare/v0.7.2...v0.7.3
[0.8.0]: https://github.com/ralvarezdev/termkit/compare/v0.7.3...v0.8.0
[0.9.0]: https://github.com/ralvarezdev/termkit/compare/v0.8.0...v0.9.0
[0.10.0]: https://github.com/ralvarezdev/termkit/compare/v0.9.0...v0.10.0
[0.11.0]: https://github.com/ralvarezdev/termkit/compare/v0.10.0...v0.11.0
[0.11.1]: https://github.com/ralvarezdev/termkit/compare/v0.11.0...v0.11.1
[0.11.2]: https://github.com/ralvarezdev/termkit/compare/v0.11.1...v0.11.2
[0.11.3]: https://github.com/ralvarezdev/termkit/compare/v0.11.2...v0.11.3
[0.12.0]: https://github.com/ralvarezdev/termkit/compare/v0.11.3...v0.12.0
[0.13.0]: https://github.com/ralvarezdev/termkit/compare/v0.12.0...v0.13.0
[0.14.0]: https://github.com/ralvarezdev/termkit/compare/v0.13.0...v0.14.0
[0.15.0]: https://github.com/ralvarezdev/termkit/compare/v0.14.0...v0.15.0
[0.16.0]: https://github.com/ralvarezdev/termkit/compare/v0.15.0...v0.16.0
[0.17.0]: https://github.com/ralvarezdev/termkit/compare/v0.16.0...v0.17.0
[0.18.0]: https://github.com/ralvarezdev/termkit/compare/v0.17.0...v0.18.0
[0.19.0]: https://github.com/ralvarezdev/termkit/compare/v0.18.0...v0.19.0
[0.19.1]: https://github.com/ralvarezdev/termkit/compare/v0.19.0...v0.19.1
[0.20.0]: https://github.com/ralvarezdev/termkit/compare/v0.19.1...v0.20.0
[0.21.0]: https://github.com/ralvarezdev/termkit/compare/v0.20.0...v0.21.0
[0.22.0]: https://github.com/ralvarezdev/termkit/compare/v0.21.0...v0.22.0
[0.23.0]: https://github.com/ralvarezdev/termkit/compare/v0.22.0...v0.23.0
[0.24.0]: https://github.com/ralvarezdev/termkit/compare/v0.23.0...v0.24.0
[0.25.0]: https://github.com/ralvarezdev/termkit/compare/v0.24.0...v0.25.0
[0.26.0]: https://github.com/ralvarezdev/termkit/compare/v0.25.0...v0.26.0
[0.27.0]: https://github.com/ralvarezdev/termkit/compare/v0.26.0...v0.27.0
[0.28.0]: https://github.com/ralvarezdev/termkit/compare/v0.27.0...v0.28.0
[0.29.0]: https://github.com/ralvarezdev/termkit/compare/v0.28.0...v0.29.0
[0.30.0]: https://github.com/ralvarezdev/termkit/compare/v0.29.0...v0.30.0
[0.31.0]: https://github.com/ralvarezdev/termkit/compare/v0.30.0...v0.31.0
[0.32.0]: https://github.com/ralvarezdev/termkit/compare/v0.31.0...v0.32.0
[0.33.0]: https://github.com/ralvarezdev/termkit/compare/v0.32.0...v0.33.0
[0.34.0]: https://github.com/ralvarezdev/termkit/compare/v0.33.0...v0.34.0
[0.35.0]: https://github.com/ralvarezdev/termkit/compare/v0.34.0...v0.35.0
[0.36.0]: https://github.com/ralvarezdev/termkit/compare/v0.35.0...v0.36.0
[0.37.0]: https://github.com/ralvarezdev/termkit/compare/v0.36.0...v0.37.0
[0.38.0]: https://github.com/ralvarezdev/termkit/compare/v0.37.0...v0.38.0
[0.39.0]: https://github.com/ralvarezdev/termkit/compare/v0.38.0...v0.39.0
[0.40.0]: https://github.com/ralvarezdev/termkit/compare/v0.39.0...v0.40.0
[0.41.0]: https://github.com/ralvarezdev/termkit/compare/v0.40.0...v0.41.0
[0.42.0]: https://github.com/ralvarezdev/termkit/compare/v0.41.0...v0.42.0
[0.43.0]: https://github.com/ralvarezdev/termkit/compare/v0.42.0...v0.43.0
[0.44.0]: https://github.com/ralvarezdev/termkit/compare/v0.43.0...v0.44.0
[0.45.0]: https://github.com/ralvarezdev/termkit/compare/v0.44.0...v0.45.0
[0.46.0]: https://github.com/ralvarezdev/termkit/compare/v0.45.0...v0.46.0
[0.46.1]: https://github.com/ralvarezdev/termkit/compare/v0.46.0...v0.46.1
[0.46.2]: https://github.com/ralvarezdev/termkit/compare/v0.46.1...v0.46.2
[0.47.0]: https://github.com/ralvarezdev/termkit/compare/v0.46.2...v0.47.0
[0.48.0]: https://github.com/ralvarezdev/termkit/compare/v0.47.0...v0.48.0
[0.48.1]: https://github.com/ralvarezdev/termkit/compare/v0.48.0...v0.48.1
[0.49.0]: https://github.com/ralvarezdev/termkit/compare/v0.48.1...v0.49.0
[0.50.0]: https://github.com/ralvarezdev/termkit/compare/v0.49.0...v0.50.0
[0.51.0]: https://github.com/ralvarezdev/termkit/compare/v0.50.0...v0.51.0
[0.52.0]: https://github.com/ralvarezdev/termkit/compare/v0.51.0...v0.52.0
[0.52.1]: https://github.com/ralvarezdev/termkit/compare/v0.52.0...v0.52.1
[0.53.0]: https://github.com/ralvarezdev/termkit/compare/v0.52.1...v0.53.0
[0.53.1]: https://github.com/ralvarezdev/termkit/compare/v0.53.0...v0.53.1
[0.53.2]: https://github.com/ralvarezdev/termkit/compare/v0.53.1...v0.53.2
[0.53.3]: https://github.com/ralvarezdev/termkit/compare/v0.53.2...v0.53.3
[0.54.0]: https://github.com/ralvarezdev/termkit/compare/v0.53.3...v0.54.0
[0.55.0]: https://github.com/ralvarezdev/termkit/compare/v0.54.0...v0.55.0
[0.56.0]: https://github.com/ralvarezdev/termkit/compare/v0.55.0...v0.56.0
[0.57.0]: https://github.com/ralvarezdev/termkit/compare/v0.56.0...v0.57.0
[0.58.0]: https://github.com/ralvarezdev/termkit/compare/v0.57.0...v0.58.0
[0.59.0]: https://github.com/ralvarezdev/termkit/compare/v0.58.0...v0.59.0
[0.60.0]: https://github.com/ralvarezdev/termkit/compare/v0.59.0...v0.60.0
[0.61.0]: https://github.com/ralvarezdev/termkit/compare/v0.60.0...v0.61.0
[0.62.0]: https://github.com/ralvarezdev/termkit/compare/v0.61.0...v0.62.0
[0.63.0]: https://github.com/ralvarezdev/termkit/compare/v0.62.0...v0.63.0
[0.64.0]: https://github.com/ralvarezdev/termkit/compare/v0.63.0...v0.64.0
[0.64.1]: https://github.com/ralvarezdev/termkit/compare/v0.64.0...v0.64.1
[0.65.0]: https://github.com/ralvarezdev/termkit/compare/v0.64.1...v0.65.0
[0.65.1]: https://github.com/ralvarezdev/termkit/compare/v0.65.0...v0.65.1
[0.65.2]: https://github.com/ralvarezdev/termkit/compare/v0.65.1...v0.65.2
[0.65.3]: https://github.com/ralvarezdev/termkit/compare/v0.65.2...v0.65.3
[0.65.4]: https://github.com/ralvarezdev/termkit/compare/v0.65.3...v0.65.4
