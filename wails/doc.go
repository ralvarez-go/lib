// Package wailskit holds the stdlib-only pieces a Wails desktop shell needs to
// wrap a web app that already talks to a remote API.
//
// A webview loads the app from a custom scheme, and WebKit ignores Set-Cookie
// on responses served that way, so an API that authenticates with cookies logs
// the user out at once. [Proxy] fixes that: the shell forwards API calls, keeps
// the session cookies itself in a [Jar], attaches them to later requests and
// hides them from the page. [SPA] serves a built single-page app, and [Handler]
// combines the two for the shell's asset server.
//
// The package depends on the standard library only. The Wails-facing helpers
// (window options, injected window controls) live in the window subpackage.
package wailskit
