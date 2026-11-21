---
title: Move the CLI root scaffold into term/cli
priority: p1
section: libs
---
`term/cli` carries only the output `Printer` and the `-o` flag; every binary re-implements the root command around it, and the exit codes disagree:

| binary | scaffold | exit codes |
| --- | --- | --- |
| `ralvafi` | `internal/clisetup` 232 lines (`UsageError`, `ExecuteRoot`, `--config/--verbose/--quiet`) | `errkind` to 0..6 |
| `autobacklog` | `cmd/rdk` (root plus commands) | 0,1,2,3,4,5,6 |
| `ralvadocket` | `internal/rdk` 739 lines | none (`portal`) |
| `ralvaskills` | `cmd/rsk` `root.go`/`setup.go`/`flags.go` | `exitError=1`, `exitAborted=130` |
| `ralvagym` | `cmd/gym/run.go` | `exitError=1`, `exitUsage=2` |
| `autoreports` | `internal/devtrack/command` 4,018 lines | unknown |

What to move: `cli.Root(Config{Name, Version, ConfigSpec})` (persistent `--config`, `--verbose`, `--quiet`, `--no-color`), `cli.ExitCode(err)` with one `errkind.Kind` table, `cli.Version()` from `debug.ReadBuildInfo`, and the `mcp` subcommand wiring that every CLI repeats (`rdk mcp`, `rsk mcp`, `gym mcp`). `Printer` stays as it is.

Exit: `rdk`, `rsk`, `gym` and `ralvafi` run on it; one exit-code table lives in `term/cli`; the local scaffolds are deleted. Related: the `go-cli-house` skill in the personal skills repo.
### Progress 2026-11-21
`term` v0.73.0 ships the scaffold: `NewRoot`, `Run`/`Main`, `ExitCode`/`ExitCodeWith`,
`WithClassifier`, `ExitCoder`, `VersionString`/`SetupVersion`. `rdk` (autobacklog) adopted it and
deleted its local exit switch and `buildVersion`.
Remaining: `rsk` (ralvaskills), `gym` (ralvagym) and `ralvafi`.
2026-11-21: `ralvafi` adopted it too — all three binaries call `cli.Main`, `internal/clisetup` keeps
only the config/logging flags, and the ldflags point at `cli.{Version,Commit,BuildDate}`. Exit codes
now follow the shared table (3/4/5/6) instead of 1 for every failure.
Remaining: `rsk` (ralvaskills) and `gym` (ralvagym).
2026-11-21: `ralvagym` adopted the contract half — `cli.ExitCode`, the shared exit constants and
`cli.VersionString` for `gym` and `gymmcp`; it keeps its flag dispatcher because each command owns a
flag set and the MCP gateway owns its CLI. Only `rsk` remains.
2026-11-21: `ralvaskills` adopted it last — `rsk` builds with `cli.NewRoot`, stamps the shared vars
and maps through `cli.ExitCode`, keeping its own `execute` for the context it cancels on (abort or
signal still exits 130). Closed: `rdk`, `rsk` and `ralvafi` build their root with `cli.NewRoot` and
exit through `cli.Main`/`cli.Run`; `gym` takes `cli.ExitCode` and the version stamp but keeps its
flag dispatcher, because every command owns a flag set and the MCP gateway owns its CLI. `term`
released 0.71.0 (root, exit table, version), 0.72.0 (`ExitCoder`) and 0.73.0 (`WithClassifier`).
