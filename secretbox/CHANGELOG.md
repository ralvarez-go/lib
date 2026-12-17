# Changelog

All notable changes to this module are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the module adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-17

### Added

- `secretbox.New` and `NewKeyring` for versioned AES-256-GCM sealing, with `Seal`, `Open`,
  `Reseal` for lazy key rotation, `CurrentVersion`, and length-prefixed `AAD` encoding.
- Strict sentinels `ErrInvalidKey`, `ErrInvalidKeyVersion`, `ErrUnknownKeyVersion`,
  `ErrMalformed`, `ErrUnsupportedScheme`, and `ErrInvalidCiphertext`.
- A labelled envelope (`enc:v<N>:aes256gcm-aad:...`) that reserves scheme space for a future
  hybrid post-quantum envelope; the module imports only the standard library.
