---
title: 'config/viper: own the XDG search, CONFIG_FILE_<service> and ~ expansion'
priority: p2
section: libs
---
Seven `internal/config` packages (378 to 1,871 lines) repeat the same three helpers: the `$XDG_CONFIG_HOME/<service>` search list, `CONFIG_FILE_<service>` pointing at another file, and expanding `~` in a path with an error when the variable is unset, so a missing `HOME` does not become an empty path.

`config/viper.Options` already takes `Service` and `Dirs`. Add `viper.DefaultDirs(service)`, `viper.ExpandHome(path)` and a non-empty-path validation helper; keep the config struct, its defaults and its `Validate` in the app.

Exit: `autobacklog`, `ralvadocket`, `ralvaskills` and `ralvafi` drop their `dirs()`/`expandPath` copy; one search order and one error. Related: uns-platform c6b8zn.

### Closed 2026-11-21
`lib/config` v0.8.0/0.8.1 ships `AppConfigDir`/`AppConfigDirs` and `Expand` (variables and a leading
`~`, an unset variable is an error). `autobacklog` (`721991c`, cleanup `2f78b35`) drops `dirs()` and
its local expansion; `ralvafi` (`bbfb3707`) expands the search list, which fixes the literal
`$HOME/.finance` entry.

`ralvaskills` keeps its own helper on purpose: it forces `~/.config` on Windows, where the shared
helper follows the platform. `ralvadocket` has no copy to drop.
