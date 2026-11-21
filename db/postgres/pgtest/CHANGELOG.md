# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.1] - 2026-11-21
### Changed
- The testcontainers graph moved: go-ansiterm, go-winio, containerd/log, purego, gopsutil and
  yaml/v3. All indirect; no direct requirement and no API changed.

## [0.1.0] - 2026-11-20

### Added
- The module is new: a throwaway Postgres container for tests, with the DSN, pool and schema helpers the data modules share. It lives in its own module so the package under test
  never carries a container runtime in its dependency graph.
