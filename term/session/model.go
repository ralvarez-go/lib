package session

import (
	"sync"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/spf13/cobra"

	"go.ralva.dev/lib/term"
	"go.ralva.dev/lib/term/form"
	termformat "go.ralva.dev/lib/term/format"
	"go.ralva.dev/lib/term/huh"
)

type (
	// item is one runnable command in the picker.
	item struct {
		cmd   *cobra.Command
		path  string
		group string
	}

	// groupDelegate renders the picker with real section headers: the first
	// visible item of each cobra group is preceded by its group title, every
	// other item by a blank line, so each item occupies groupItemHeight rows.
	groupDelegate struct { //nolint:govet // fieldalignment wants colors first (8 bytes), but embeddedstructfieldcheck requires the embedded field first
		list.DefaultDelegate

		colors termformat.Theme
	}

	// runProgress is the Progress the session hands a running command. The
	// command may report from any goroutine, so every field is read and written
	// under the mutex (the UI renders from the event loop).
	runProgress struct {
		label string
		done  int
		total int
		mu    sync.Mutex
	}

	// screen is which of the session's screens is showing.
	screen int

	// runMsg reports a finished captured run back to the session.
	runMsg struct {
		capture *term.Capture
		err     error
	}

	// toast is a transient outcome shown over the picker's footer; it retires
	// itself after a few seconds (toastErrorDuration for a failure).
	toast struct {
		text string
		kind toastKind
		id   int
	}

	// toastKind styles and times a toast.
	toastKind int

	// toastExpireMsg retires the toast with id, when it is still the current
	// one: a later toast bumps the id, so a stale tick is ignored.
	toastExpireMsg struct{ id int }

	// Model is the whole interactive session.
	Model struct {
		list         list.Model
		fieldOpts    form.Options
		prefill      Prefill
		history      History
		resultErr    error
		theme        ThemeStore
		root         *cobra.Command
		rowAction    RowAction
		run          RunFunc
		target       *cobra.Command
		capture      *term.Capture
		result       *term.ResultView
		resultSource *cobra.Command
		form         *huh.Form
		formOpts     huh.Options
		colors       termformat.Theme
		progress     runProgress
		prompt       string
		title        string
		crumb        string
		helpText     string
		themeName    string
		keys         term.KeyMap
		rowArgv      []string
		lastArgv     []string
		themes       []string
		spin         spinner.Model
		toast        toast
		bar          progress.Model
		width        int
		themeCursor  int
		height       int
		toastSeq     int
		screen       screen
		returnTo     screen
		accessible   bool
		mouse        bool
		running      bool
		help         bool
	}
)
