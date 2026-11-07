# wailskit

The shared pieces of a [Wails v3](https://v3.wails.io) desktop shell that wraps a web app which
already talks to a remote API. The app and the API stay as they are; the shell serves the build,
forwards API calls and looks native.

```go
dist, _ := fs.Sub(assets, "frontend/dist")
handler, proxy, err := wailskit.Handler(wailskit.Config{
    Assets: dist,
    API:    wailskit.ProxyConfig{Target: apiURL},
    Routes: []string{"/v1/", "GET /health"},
})
if err != nil {
    log.Fatal(err)
}
_ = proxy // proxy.Jar().Clear() signs the user out

app := application.New(application.Options{
    Name:   "Finance",
    Assets: application.AssetOptions{Handler: handler},
})
app.Window.NewWithOptions(window.Options(window.Config{Title: "Finance"}))
if err := app.Run(); err != nil {
    log.Fatal(err)
}
```

## The problem this solves

A Wails webview loads the app from a custom scheme. WebKit ignores `Set-Cookie` on responses that
come from a custom-scheme handler, so an API that logs in with cookies answers 200, sets its
cookies, and the next request carries none: the user is signed out at once. Rewriting cookie
attributes does not help, because the cookie is never stored at all.

`Proxy` keeps the session in the shell instead. It attaches the stored cookies to each outgoing
request, removes `Set-Cookie` from each response, and removes the `Origin` header so a
browser-oriented origin check does not reject the shell. The page never holds a token. The
session lives in memory, so a restart signs the user out; persisting it (an OS keychain) is up to
the shell.

## Packages

| Package | Imports | What it holds |
|---|---|---|
| `wailskit` | stdlib only | `Jar`, `Proxy`, `SPA`, `Handler` |
| `wailskit/window` | Wails v3 (cgo) | `Options`, `ControlsScript`: per-OS window options |

`window` needs cgo and the platform webview headers (Fedora: `gtk4-devel`, `webkitgtk6.0-devel`;
Ubuntu: `libgtk-4-dev`, `libwebkitgtk-6.0-dev`). The root package builds without them.

## Window styling by OS

| OS | Result | Status |
|---|---|---|
| Linux | Frameless; a small minimise, maximise and close cluster in the top-right corner; the app's own `<header>` moves the window | run |
| Windows | Mica backdrop, system theme | compiles, not run |
| macOS | Transparent native title bar, or the page under it with `MacInset` | compiles, not run |

On Linux the cluster is injected with the window's `JS` option and carries its own styles (the
`CSS` option did not apply under GTK4 in testing). Set `DragSelector` to the app header's selector,
`ControlsHeight` to its height, or `NativeChrome` to keep the GTK header bar.

## Phones

`window.Options` returns plain options for `android` and `ios`: the system draws the bars, so nothing is
injected. Three things a phone shell must still handle itself (the finance spike has working examples):

- **The API address.** An app has no environment, so `FINANCE_API_URL` cannot be read. Set the target in code,
  with a build-tagged file for Android (the emulator reaches the host at `10.0.2.2`).
- **System-bar insets.** Android 15 and later draws edge-to-edge for apps targeting API 35 or newer; pad the root
  view by the insets in `MainActivity` (the scaffold's file, which regenerating the scaffold overwrites).
- **A full JDK.** Gradle needs `javac`; a runtime-only JDK fails with "does not provide the required capabilities".
- **API calls from the web view.** A Wails v3 Android web view gives the asset handler every request as a bodiless
  `GET` and turns any status but 200 into "asset not found", so a sign-in `POST` never reaches the API and the app
  shows a network error. Turn on `Config.FetchShim` and register a `Fetcher` as a service:

  ```go
  handler, _, err := wailskit.Handler(wailskit.Config{
      Assets: dist, API: wailskit.ProxyConfig{Target: target}, Routes: []string{"/v1/", "/health"},
      FetchShim: runtime.GOOS == "android",
  })
  app := application.New(application.Options{
      Assets:   application.AssetOptions{Handler: handler},
      Services: []application.Service{application.NewService(wailskit.NewFetcher(handler))},
  })
  ```

  The shim is a script injected at the top of `index.html`. It wraps `window.fetch` for the `Routes` and sends
  each call (method, headers, base64 body) over the Wails JavaScript bridge to `Fetcher.Fetch`, which runs it
  through the same handler, proxy and cookie jar and returns the real status, headers and body. Everything else
  keeps the native `fetch`. It does nothing where `window.wails` is missing, and it coexists with the Wails
  runtime's own callback.

## Testing

`task test` runs the unit tests with the race detector: the jar (path scope, expiry, removal), the proxy against an
`httptest` API (cookies kept from the page, `Origin` dropped, 502 when unreachable), the SPA handler and the window
options per OS. The `window` tests need cgo and the GTK 4 and WebKitGTK 6.0 headers. What only a real webview shows
(cookie kept across a reload, dragging, the controls, theme) is checked by hand per OS; see the finance repo's
`docs/guides/wails-shell.md`. Only Linux and Android have been run.

## Known gaps

- `ProxyConfig.Origin`: the proxy deletes `Origin`, which an API with an origin check rejects; a rewrite option is
  planned.
- The jar is in memory, so a restart signs the user out; an OS keychain store is planned as a separate subpackage.
- Windows and macOS window branches compile but have never run.
- The fetch shim covers `fetch` only: not `XMLHttpRequest`, streaming bodies, or `EventSource`. It does not follow
  redirects (the response is returned as is), and an abort after the call has started is not propagated to the API.
  It has run on an Android 36 emulator, not yet on a phone.

## Not included

Mobile (Wails v3 iOS and Android are experimental), Web Push (a webview does not run service
workers; native notifications are the shell's job), passkeys inside the webview, and a keychain
token store. These are candidates once a second app needs them.
