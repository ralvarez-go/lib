# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-10-10

### Added

- `viperkit.FileSecretName`, `viperkit.ResolveFileSecret` and
  `viperkit.ResolveFileSecrets`: resolve a `<VAR>_FILE` environment variable
  into `<VAR>` at config-load time, so a secret can be mounted as a file
  instead of placed in the environment. Stdlib only.
- `viperconfig.RejectFileSecrets`: fail when a loaded TOML config file defines
  a secret key.
- `viperconfig.BindEnv`: resolve `<envVar>_FILE` and bind a viper key to
  `<envVar>` in one call.
