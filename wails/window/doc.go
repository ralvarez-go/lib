// Package window builds the main window's options for a Wails v3 shell and
// styles its title bar for the host OS.
//
// On Linux the GTK4 header bar is dropped and replaced by a small cluster of
// window controls in the top-right corner, injected into the page; the app's
// own header becomes the drag area. Windows gets a Mica backdrop and the system
// theme; macOS gets a transparent native title bar, or the page under the title
// bar when [Config.MacInset] is set.
//
// This package imports Wails and so needs cgo and the platform webview headers
// to build (GTK4 and WebKitGTK 6.0 on Linux). The root wailskit package does not.
package window
