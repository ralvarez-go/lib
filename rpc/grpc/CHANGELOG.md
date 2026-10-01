# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- `NewServer` / `ServerConfig`: recovery, logging, extra and validation interceptors in a fixed order, optional reflection.
- Standalone interceptors: `RecoveryUnary`, `RecoveryStream`, `LoggingUnary`, `LoggingStream`, `ValidateUnary`, `ValidateStream`, plus `Validator` and `InternalMessage`.
- `NewClient` / `ClientConfig`: lazy client that fails closed unless TLS or loopback plaintext is chosen (`ErrNoTransportSecurity`, `ErrConflictingTransport`, `ErrInsecureRemote`).
