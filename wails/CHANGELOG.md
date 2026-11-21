# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.4.2] - 2026-11-21
### Changed
- `ExampleFetchShim` compares the shim to `""` instead of measuring its length.

## [0.4.1] - 2026-11-20
### Changed
- Error strings name the module they come from (`wails: ...`), not the repository it was
  imported from. The sentinel values are unchanged, so `errors.Is` and `errors.As` behave
  exactly as before; only the message text differs.

## [0.4.0] - 2026-11-13

## [0.3.0] - 2026-11-07

### Added

- `Fetcher`, `FetchRequest`, `FetchResponse` and `NewFetcher`: run API calls through an `http.Handler` with the real
  method, headers, body and status. Bound as `go.ralva.dev/wailskit.Fetcher.Fetch`.
- `FetchShim(routes)` and `Config.FetchShim`: a script injected into `index.html` that sends the web app's API calls
  over the Wails JavaScript bridge to a `Fetcher`. A Wails Android web view otherwise downgrades every request to a
  bodiless `GET` and fails any status but 200, so sign-in cannot work. Opt-in; desktop is unchanged.

## [0.2.0] - 2026-11-07

### Changed

- **Breaking:** the module path is `go.ralva.dev/wailskit` (was `go.ralvarez.dev/wailskit`); every import changes. The old host keeps serving the earlier tags. Minor bump.

## [0.1.1] - 2026-11-01

### Fixed

- `window.Options` treated every OS other than Windows and macOS as Linux, so a build for
  Android or iOS got a frameless window and the injected desktop window controls. A phone
  now gets plain options and nothing is injected. Found by running the finance shell on an
  Android emulator.

## [0.1.0] - 2026-11-01

### Added

- `Jar`: a cookie store for a shell that proxies one API. It keeps name, value, path and
  expiry, matches paths per RFC 6265 and drops expired cookies.
- `Proxy`, `ProxyConfig` and `NewProxy`: forward requests to a remote API, attach the stored
  cookies, strip `Set-Cookie` and `Origin`, and answer 502 when the API is unreachable.
- `SPA`: serve a built single-page app with an `index.html` fallback for client routes.
- `Handler` and `Config`: API routes to the proxy, everything else to the app.
- `window.Options`, `window.Config` and `window.ControlsScript`: per-OS window options. Linux
  gets a frameless window with corner window controls and the app header as the drag area;
  Windows gets Mica; macOS gets a transparent title bar or an inset one. Only the Linux branch
  has been run; the Windows and macOS branches compile but are untested.

[Unreleased]: https://github.com/ralvarez-go/wailskit/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/ralvarez-go/wailskit/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/ralvarez-go/wailskit/releases/tag/v0.1.0
