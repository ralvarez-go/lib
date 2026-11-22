---
title: 'term/cli: finish the context, flags and mcp helpers'
priority: p2
section: libs
---
`r9wzxz` moved the root, the exit table and the version line into `term/cli`. Three pieces it named
are still app-side:

1. **A context for `Run`.** `rsk` and `gym` keep their own `execute` because they cancel on a context
   built with `lifecycle.NotifyContext` (rsk) or `signal.NotifyContext` (gym); `cli.Run` takes no
   context, so it cannot own that path. Add `RunContext(ctx, root, args, stdout, stderr, opts...)` or
   a `RunOption` that supplies one, so the signal and abort mapping is shared too. This is the piece
   that pays: two binaries duplicate it today.
2. **The shared flags.** `--config/--verbose/--quiet/--no-color` live in `ralvafi/internal/clisetup`
   and are hand-rolled elsewhere. Moving them couples `term/cli` to `config/viper` (the file search)
   and `obs` (log levels); decide whether the flags belong here or in `config/viper`, and do not
   import `obs` into `term`.
3. **The `mcp` subcommand helper.** `rdk`, `rsk` and `gym` each wire `mcp` (serve vs install) by
   hand. A helper needs the app's serve and install functions, so it is the least valuable.

Exit: each piece lands, or is recorded as a deliberate app concern with the reason.

### Closed 2026-11-22
1. **Landed** as `cli.WithSignals` (`term` 0.74.0), not a `RunContext`: only `rsk` ran a root under a
   signal context. `gym` is not cobra (a hand-rolled `switch` over `args[0]`), so it never had the
   duplicate; `rdk watch/mcp` and `ralvafi serve` derive their own context for one long command and
   keep it. `rsk` migrated in `7df231c` (ralvaskills). `cli.ErrInterrupted` is now
   `lifecycle.ErrInterrupted`.
2. **Dropped, an app concern.** `rsk`, `autoreports` and `ralvafi` each register the same three bools
   (help text differs) but apply them to different state: `rsk` sets `ui` globals, `ralvafi` the
   `slog` level through `clisetup`, `autoreports` its own struct. The shared part, the config-file
   search, already lives in `config` and `config/viper`. A flag helper would save three lines per
   binary and still need a per-app hook.
3. **Dropped, an app concern.** The two `rdk` copies share the serve and `install` shape, `rsk mcp`
   is 42 lines and `gym` is not cobra. What is common (writing the client config) is already
   `mcpserver/clientconfig`; the rest is each app's `Long` text, flags and server constructor.
