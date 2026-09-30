# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- `tick.Every`: blocking periodic runner with drift-free ticking, optional
  immediate first run, jitter, per-run timeout, panic recovery, error and run
  hooks, and structured logging.
- `tick.Start` and `tick.Runner`: background runner with `Stop` that waits for
  the in-flight run.
- `tick.Config`, `tick.Clock`, `tick.SystemClock` and `tick.PanicError`.
