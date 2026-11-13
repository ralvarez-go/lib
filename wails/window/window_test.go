package window

import (
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestLinuxGetsAFramelessWindowWithControls(t *testing.T) {
	t.Parallel()
	opts := optionsFor("linux", Config{Title: "Finance", DragSelector: ".top", ControlsHeight: "40px"})

	if !opts.Frameless {
		t.Error("want a frameless window")
	}
	if opts.Title != "Finance" || opts.URL != "/" || opts.Width != 1200 || opts.Height != 800 {
		t.Errorf("unexpected defaults: %q %q %dx%d", opts.Title, opts.URL, opts.Width, opts.Height)
	}
	for _, want := range []string{".top:first-of-type", "height:40px", "/wails/runtime.js", "fv-controls"} {
		if !strings.Contains(opts.JS, want) {
			t.Errorf("script is missing %q", want)
		}
	}
	for _, placeholder := range []string{"{{DRAG}}", "{{HEIGHT}}", "CSS_TEXT"} {
		if strings.Contains(opts.JS, placeholder) {
			t.Errorf("script still contains %q", placeholder)
		}
	}
}

func TestLinuxCanKeepTheNativeChrome(t *testing.T) {
	t.Parallel()
	opts := optionsFor("linux", Config{NativeChrome: true})

	if opts.Frameless || opts.JS != "" {
		t.Errorf("Frameless=%t JS=%d bytes, want a native window", opts.Frameless, len(opts.JS))
	}
}

func TestWindowsGetsMica(t *testing.T) {
	t.Parallel()
	opts := optionsFor("windows", Config{})

	if opts.Windows.BackdropType != application.Mica || opts.Frameless {
		t.Errorf("Backdrop=%v Frameless=%t, want Mica and a framed window", opts.Windows.BackdropType, opts.Frameless)
	}
}

func TestMacTitleBar(t *testing.T) {
	t.Parallel()
	if got := optionsFor("darwin", Config{}).Mac.TitleBar; !got.AppearsTransparent || got.Hide {
		t.Errorf("default title bar = %+v, want a transparent native one", got)
	}
	if got := optionsFor("darwin", Config{MacInset: true}).Mac.TitleBar; got != application.MacTitleBarHiddenInset {
		t.Errorf("inset title bar = %+v, want the hidden-inset preset", got)
	}
}

func TestPhonesGetAPlainWindow(t *testing.T) {
	t.Parallel()

	for _, goos := range []string{"android", "ios"} {
		opts := optionsFor(goos, Config{})
		if opts.Frameless || opts.JS != "" {
			t.Errorf("%s: Frameless=%t JS=%d bytes, want nothing injected", goos, opts.Frameless, len(opts.JS))
		}
	}
}
