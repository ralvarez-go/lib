# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.9.1] - 2026-11-21
### Changed
- `golang.org/x/net` v0.63.0 (was v0.62.0).

## [0.9.0] - 2026-11-21
### Changed
- **Breaking:** `email/logger` is now `email/logmailer` (package `logmailer`). The old name described
  the dependency (`slog`) instead of the adapter, next to `smtp` and `memory`, which name the
  transport. `NewMailer`, `WithPreviewRunes` and `Mailer` are unchanged.

## [0.8.0] - 2026-11-13

## [0.7.0] - 2026-11-07

### Changed
- **Breaking:** the module path is `go.ralva.dev/email` (was `go.ralvarez.dev/email`); every import changes. The old host keeps serving the earlier tags. Minor bump.

- The backlog is one file per item now: `docs/backlog/project.md` plus one file per item under `pending/`, `active/`, `done/` and `archive/`, with the item id in the filename. `docs-architect` 1.1.0 documents both layouts (this one and the list). Documentation only: no runtime change.

### Added

- `CanonicalAddress(raw)`: the canonical form of a bare address — surrounding
  whitespace removed, Unicode composed (NFC), the domain in ASCII (IDNA) and
  everything lower-cased — for storing and comparing an address (an account key,
  a recipient list). A display name, a comment or a quoted local part is rejected
  with `ErrNotBareAddress`; `NewAddress` remains the parser for the delivery form.
- `Address.Addr()`: the bare address, without the display name `String()` renders.

## [0.6.0] - 2026-10-31

### Changed
- **Breaking:** the module path is `go.ralvarez.dev/email` (was `github.com/ralvarezdev/email`); every import changes. Minor bump.

## [0.4.1] - 2026-10-13

- No functional changes.

## [0.4.0] - 2026-09-30

Note: `logger.NewMailer` now accepts variadic options (`...Option`). Calls are
source-compatible; only code that stores the function under its old exact type
`func(*slog.Logger) *Mailer` needs a wrapper.

### Security

- `smtp`: `TLSAuto` with credentials no longer authenticates over an unencrypted connection.
  Previously a man in the middle stripping the `250 STARTTLS` capability made go-mail's
  auto-discovery fall back to `SCRAM-SHA-*` / `CRAM-MD5` in cleartext, leaking an
  offline-attackable transcript and then the message. `Send` now fails with the permanent
  `smtp.ErrTLSRequired` before any `AUTH` byte is sent. `TLSNone` still allows cleartext
  authentication explicitly; `TLSAuto` without credentials still sends in cleartext.
- `smtp`: certificate verification failures and other configuration errors are now classified
  permanent (see Fixed).

### Added

- `smtp.ErrTLSRequired`, `smtp.Config.Warnings()` (advisory strings; `Validate` is unchanged)
  and `smtp.Config.Logger` (nil means `slog.Default()`); `smtp.NewMailer` logs a warning when
  `TLSAuto` is used with credentials on a port other than 465.
- `email.Message.MessageID`: optional stable `<id@domain>` Message-ID so retries of an
  ambiguous failure (reset or timeout after the DATA terminator) can be deduplicated by
  receivers; validated by `Message.Validate` (`email.ErrInvalidMessageID`). Zero keeps the
  generated-per-send behaviour.
- `email.ErrNonASCIIAddress`.
- `logger.Option` and `logger.WithPreviewRunes` (zero keeps 200, negative disables the body
  preview); `logger.NewMailer` takes optional options.

### Changed

- `email.NewAddress` converts an internationalized domain to IDNA punycode
  (`a@bücher.de` becomes `a@xn--bcher-kva.de`) and rejects a non-ASCII local part with
  `ErrNonASCIIAddress` (SMTPUTF8 is not supported). The root package now imports
  `golang.org/x/net/idna`.
- `logger` documentation now warns that the adapter logs subjects and body previews
  (reset tokens, magic links) and is for local development only. Defaults are unchanged.

### Fixed

- `smtp` error classification: TLS/x509 certificate verification errors, "STARTTLS required
  but not offered", "no supported authentication mechanism" and "plain auth not supported"
  were reported transient and therefore retried forever; they are now permanent.
- The `context.AfterFunc` that closes the connection on cancellation is now stopped after
  the exchange.

## [0.3.0] - 2026-09-30

### Added

- `smtp.Config.Timeout` (zero means `smtp.DefaultTimeout`, 30s), `Config.LocalName`
  (EHLO name, zero means `localhost`), `Config.TLS` and `Config.TLSConfig`.
- `smtp.TLSMode` with `TLSAuto` (zero value, previous behaviour; **opportunistic and
  downgradable**: an attacker who strips `STARTTLS` makes it fall back to plaintext, and with
  credentials configured go-mail could then authenticate with SCRAM/CRAM-MD5 in cleartext,
  which is fixed in the next release; use `TLSStartTLSRequired` in production), `TLSStartTLSRequired`,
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

[Unreleased]: https://github.com/ralvarezdev/email/compare/v0.4.1...HEAD
[0.1.0]: https://github.com/ralvarezdev/email/releases/tag/v0.1.0
[0.1.1]: https://github.com/ralvarezdev/email/compare/v0.1.0...v0.1.1
[0.1.2]: https://github.com/ralvarezdev/email/compare/v0.1.1...v0.1.2
[0.1.3]: https://github.com/ralvarezdev/email/compare/v0.1.2...v0.1.3
[0.2.0]: https://github.com/ralvarezdev/email/compare/v0.1.3...v0.2.0
[0.2.1]: https://github.com/ralvarezdev/email/compare/v0.2.0...v0.2.1
[0.2.2]: https://github.com/ralvarezdev/email/compare/v0.2.1...v0.2.2
[0.3.0]: https://github.com/ralvarezdev/email/compare/v0.2.2...v0.3.0
[0.4.0]: https://github.com/ralvarezdev/email/compare/v0.3.0...v0.4.0
[0.4.1]: https://github.com/ralvarezdev/email/compare/v0.4.0...v0.4.1
