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

## Not included

Mobile (Wails v3 iOS and Android are experimental), Web Push (a webview does not run service
workers; native notifications are the shell's job), passkeys inside the webview, and a keychain
token store. These are candidates once a second app needs them.
