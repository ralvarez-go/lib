# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `smtp.Config.Timeout` (zero means `smtp.DefaultTimeout`, 30s), `Config.LocalName`
  (EHLO name, zero means `localhost`), `Config.TLS` and `Config.TLSConfig`.
- `smtp.TLSMode` with `TLSAuto` (zero value, previous behaviour), `TLSStartTLSRequired`,
  `TLSImplicit` and `TLSNone`.
- `smtp.Config.Validate` and its sentinel errors (`ErrNoHost`, `ErrInvalidPort`, `ErrNoFrom`,
  `ErrNoCredentials`, `ErrInvalidTLSMode`, `ErrInvalidTimeout`).
- `smtp.SendError.IsPermanent` and `Temporary`, and the `email.Classified` interface.
- In-process scripted SMTP server used by the `smtp` tests.

### Changed

- `smtp.Mailer.Send` honors context cancellation and deadline during the whole SMTP
  exchange; context and network errors are reported as transient `*SendError`s.
- The SMTP transport is now [go-mail](https://github.com/wneessen/go-mail) instead of the
  unmaintained `gopkg.in/gomail.v2`. Messages carry generated `Date` and `Message-ID` headers.
- Plain-text `PLAIN`/`LOGIN` authentication is refused over an unencrypted connection
  (also on localhost) unless `Config.TLS` is `TLSNone`.

### Fixed

- `email.NewAddress` stored the raw input instead of the parsed address, so
  `"Name <a@b.c>"` produced a malformed `Address`. It now stores the parsed address and uses
  the parsed display name when none is given.

### Removed

- The `gopkg.in/gomail.v2` dependency.

## [0.2.2] - 2026-09-30

### Changed

- Require Go 1.27.1 and golangci-lint 2.14.0.
- Make the golangci-lint configuration valid against the v2 schema.

## [0.2.1] - 2026-09-30

### Fixed

- `logger`: truncate the text preview on a rune boundary.
- Let `task tag` run unattended.

### Changed

- Move CI to `workflow_dispatch` only and add a local `act` runner.
- Integrate Go tools into mise, migrate betteralign to the GitHub releases backend and add
  Trivy scanning.
- Normalize line endings to LF via `.gitattributes`; update the repo-tooling skill to 1.2.0.

## [0.2.0] - 2026-07-08

### Changed

- Harmonize adapter documentation, expand test coverage and modernize the code structure.
- Introduce a CI pipeline, tool version pinning and Dependabot automation.

## [0.1.3] - 2026-07-06

### Changed

- Remediate structural violations reported by the architectural linters.

## [0.1.2] - 2026-07-06

### Changed

- Integrate Go architectural linters (`varnamelen`, `errname`, `mnd` and custom style guards).

### Fixed

- `goimports` formatting violation in the test harness.

## [0.1.1] - 2026-07-04

### Added

- `tag` task, betteralign tasks and modernize/gocritic linter configuration.

### Changed

- Audit the code against the review checklist and reorder declarations.

## [0.1.0] - 2026-06-19

### Added

- Core `Mailer` interface, `Message` and validated `Address` types.
- `smtp`, `memory` and `logger` adapters and the validation test suite.
- Architecture specification for the decoupled mailer service.

[Unreleased]: https://github.com/ralvarezdev/email/compare/v0.2.2...HEAD
[0.2.2]: https://github.com/ralvarezdev/email/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/ralvarezdev/email/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/ralvarezdev/email/compare/v0.1.3...v0.2.0
[0.1.3]: https://github.com/ralvarezdev/email/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/ralvarezdev/email/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/ralvarezdev/email/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/ralvarezdev/email/releases/tag/v0.1.0
