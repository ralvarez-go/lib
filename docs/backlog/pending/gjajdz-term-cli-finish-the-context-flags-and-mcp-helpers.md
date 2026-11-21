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
