package window

import (
	_ "embed"
	"encoding/json"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	defaultTitle         = "App"
	defaultWidth         = 1200
	defaultHeight        = 800
	defaultURL           = "/"
	defaultDragSelector  = "header"
	defaultControlHeight = "var(--header-h, 48px)"
)

//go:embed controls.css
var controlsCSS string

//go:embed controls.js
var controlsJS string

// Config describes the main window. The zero value is usable.
type Config struct {
	// Title is the window title. Default "App".
	Title string
	// URL is the first page, served by the asset handler. Default "/".
	URL string
	// DragSelector is the CSS selector of the app's header, which moves the
	// window when the frameless Linux bar is in use. It must be a single
	// selector, not a list. Default "header".
	DragSelector string
	// ControlsHeight is the CSS height of the control cluster, so it lines up
	// with the app's header. Default "var(--header-h, 48px)".
	ControlsHeight string
	// Width and Height are the initial size. Defaults 1200 and 800.
	Width, Height int
	// NativeChrome keeps the platform's own title bar on Linux.
	NativeChrome bool
	// MacInset extends the page under the macOS title bar. The app's header then
	// needs top padding for the traffic lights.
	MacInset bool
}

// Options returns the window options for the host OS.
func Options(cfg Config) application.WebviewWindowOptions {
	return optionsFor(runtime.GOOS, cfg)
}

func optionsFor(goos string, cfg Config) application.WebviewWindowOptions {
	opts := application.WebviewWindowOptions{
		Title:  orDefault(cfg.Title, defaultTitle),
		URL:    orDefault(cfg.URL, defaultURL),
		Width:  orDefaultInt(cfg.Width, defaultWidth),
		Height: orDefaultInt(cfg.Height, defaultHeight),
	}

	switch goos {
	case "darwin":
		opts.Mac = application.MacWindow{
			TitleBar: application.MacTitleBar{AppearsTransparent: true},
			Backdrop: application.MacBackdropNormal,
		}
		if cfg.MacInset {
			opts.Mac.TitleBar = application.MacTitleBarHiddenInset
		}
	case "windows":
		// Mica tints the title bar with the wallpaper on Windows 11 and falls
		// back to a plain frame on older builds.
		opts.Windows = application.WindowsWindow{
			BackdropType: application.Mica,
			Theme:        application.SystemDefault,
		}
	case "android", "ios":
		// A phone has no window to style: the system draws the bars and the page
		// fills the rest, so nothing is injected.
	default:
		if !cfg.NativeChrome {
			opts.Frameless = true
			opts.JS = ControlsScript(cfg)
		}
	}

	return opts
}

// ControlsScript returns the script that adds the corner window controls and
// the drag regions, with its styles inlined. It is what Options sets as the
// window's JS on Linux, exposed for a shell that wants it elsewhere.
func ControlsScript(cfg Config) string {
	css := strings.NewReplacer(
		"{{HEIGHT}}", orDefault(cfg.ControlsHeight, defaultControlHeight),
		"{{DRAG}}", orDefault(cfg.DragSelector, defaultDragSelector),
	).Replace(controlsCSS)
	// JSON string syntax is valid JavaScript, so the CSS goes in as a literal.
	quoted, err := json.Marshal(css)
	if err != nil {
		// Marshaling a string cannot fail.
		panic(err)
	}

	return strings.Replace(controlsJS, "CSS_TEXT", string(quoted), 1)
}

func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}

	return s
}

func orDefaultInt(n, fallback int) int {
	if n == 0 {
		return fallback
	}

	return n
}
