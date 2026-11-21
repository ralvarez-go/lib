// Package form builds an interactive parameter form for a cobra command: it
// infers a field kind for each flag (bool toggle, enum select, date, numeric,
// or text), renders the right widget for it, validates input, and resolves the
// form back to an argv.
//
// It exists so CLIs that share term don't each grow their own flag-to-field
// code — devtrack, rsk, and the finance CLI all had near-identical forms that
// treated every flag as free text.
package form

import (
	"regexp"
	"strconv"
	"time"

	"github.com/charmbracelet/bubbles/textinput"

	"go.ralva.dev/lib/term"
	termformat "go.ralva.dev/lib/term/format"
)

type (
	// Kind is what a field is, so the form renders and validates it properly
	// instead of treating everything as text.
	Kind int

	// Field is one prompt: the flag it resolves to, how it's shown, and its
	// current value.
	Field struct {
		// SuggestFunc, when set, returns autocomplete values for the field;
		// the renderer re-evaluates it, so it can be API-backed.
		SuggestFunc func() []string
		// Hidden, when set, lets the field be shown or hidden on its own as
		// other values change.
		Hidden func() bool
		Label  string
		Help   string
		def    string
		Name   string
		// Step is the wizard step the field belongs to; the renderer shows
		// each step as its own group, and consecutive fields share one.
		Step    string
		Options []string
		// Suggestions are static autocomplete values for a text field.
		Suggestions []string
		// defSelected is a multi-select's default selection.
		defSelected []string
		input       textinput.Model
		Kind        Kind
		// Positional marks a field that resolves to a positional argument, not
		// a flag; Variadic lets it take several whitespace-separated values.
		Positional bool
		Variadic   bool
		Required   bool
		boolDef    bool
		boolVal    bool
	}

	// Options extends how flags are inferred into fields. Its zero value is the
	// package default; the lists add to the built-in hints, they don't replace
	// them.
	Options struct {
		// Suggest, when set, returns the autocomplete values for a flag name,
		// assigned to each field's Suggestions.
		Suggest func(flag string) []string
		// Steps maps a flag name to its wizard step, assigned to each field's
		// Step.
		Steps map[string]string
		// SecretNames are extra name fragments that mark a string flag as a
		// secret (matched case-insensitively, as substrings): "pin", "otp".
		SecretNames []string
		// DateNames are extra flag names (lowercase, exact) that hold a date.
		DateNames []string
		// DateTimeNames are extra flag names (lowercase, exact) that hold a
		// date and time in DateTimeLayout.
		DateTimeNames []string
		// FileNames are extra flag names (lowercase, exact) that hold a path.
		FileNames []string
		// TextAreaNames are extra flag names (lowercase, exact) that hold
		// multi-line text.
		TextAreaNames []string
		// MultiNames are extra flag names (lowercase, exact) that hold several
		// values picked from a fixed set. It is opt-in: a slice flag becomes a
		// multi-select only when its name is listed and its usage names the
		// choices ("a|b|c").
		MultiNames []string
	}

	// Model is the bubbletea form: nav, typed widgets, validation, and argv.
	Model struct {
		theme     termformat.Theme
		keys      term.KeyMap
		now       time.Time
		title     string
		subtitle  string
		err       string
		fields    []*Field
		index     int
		width     int
		height    int
		confirm   bool
		submitted bool
		canceled  bool
	}
)

const (
	// KindText is free text.
	KindText Kind = iota

	// KindBool is a boolean toggle.
	KindBool

	// KindEnum is a fixed set of options.
	KindEnum

	// KindDate is a date input.
	KindDate

	// KindInt is an integer.
	KindInt

	// KindFloat is a decimal number.
	KindFloat

	// KindDuration is a Go duration string ("1h30m").
	KindDuration

	// KindSecret is free text that is masked while typed and redacted when the
	// command line is displayed (tokens, passwords).
	KindSecret

	// KindFile is a filesystem path, rendered with a file picker.
	KindFile

	// KindTextArea is free text over several lines.
	KindTextArea

	// KindNote is a read-only notice, not a value: it renders a block of text
	// and contributes nothing to argv.
	KindNote

	// KindDateTime is a date and time in the DateTimeLayout ("2006-01-02T15:04").
	KindDateTime

	// KindMultiSelect is several values picked from a fixed set (Options); it
	// resolves to a repeated flag, --name=a --name=b.
	KindMultiSelect
)

const (
	formCharLimit     = 256
	defaultInputWidth = 40
	minInputWidth     = 20
	widthMargin       = 8
	formHintWidth     = 48

	// DateTimeLayout is the date-and-time text a KindDateTime field expects.
	DateTimeLayout = "2006-01-02T15:04"
)

var (
	// enumPattern finds an "a|b|c" option list inside a flag's usage string —
	// the convention these CLIs already use ("granularity: daily|weekly|monthly").
	enumPattern = regexp.MustCompile(`\b([A-Za-z0-9_.:-]+(?:\|[A-Za-z0-9_.:-]+)+)\b`)

	// secretNameParts are name fragments that mark a string flag as a secret.
	secretNameParts = []string{"token", "password", "passwd", "passphrase", "secret", "api-key", "apikey"}

	// argsNonArgs are Use-string tokens that name cobra machinery, not arguments.
	argsNonArgs = map[string]bool{"flags": true, "options": true, "command": true}

	// textAreaFlagNames are flag names that hold multi-line text on their own.
	textAreaFlagNames = map[string]bool{
		"notes": true, "note": true, "body": true, "message": true,
		"comment": true, "description": true,
	}

	// fileFlagNames are flag names that name a filesystem path on their own.
	fileFlagNames = map[string]bool{
		"file": true, "path": true, "dir": true, "directory": true,
		"src": true, "source": true, "dest": true, "destination": true,
	}

	// dateFlagNames are flag names whose value is a date even without a format
	// hint in the usage.
	dateFlagNames = map[string]bool{
		"from": true, "to": true, "date": true, "start": true, "end": true,
		"since": true, "until": true, "after": true, "before": true, "week": true,
	}
)

// String returns the kind's name, for debugging and error output.
func (k Kind) String() string {
	switch k {
	case KindText:
		return "text"
	case KindBool:
		return "bool"
	case KindEnum:
		return "enum"
	case KindDate:
		return "date"
	case KindInt:
		return "int"
	case KindFloat:
		return "float"
	case KindDuration:
		return "duration"
	case KindSecret:
		return "secret"
	case KindFile:
		return "file"
	case KindTextArea:
		return "textarea"
	case KindNote:
		return "note"
	case KindMultiSelect:
		return "multiselect"
	case KindDateTime:
		return "datetime"
	default:
		return "kind(" + strconv.Itoa(int(k)) + ")"
	}
}
