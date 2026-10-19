# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/). Entries start at
the next release; earlier history is in `git log`.

## [Unreleased]

## [0.65.4] - 2026-10-19

### Deprecated

- `PadLeft`, `PadRight`, `MaxWidth`, `Wrap`, `MatchHeader` and `SelectAligns`: no
  caller in the workspace. Use `lipgloss.Width`, `ansi.Wordwrap`, `ColumnIndex`
  and the `SelectAlign` constants. Removal in the next major.
