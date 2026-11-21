// Package huh renders term form fields with charmbracelet/huh instead of
// the hand-rolled form.Model. It keeps term's flag→kind inference and date
// grammar, and hands rendering to huh (groups, selects, confirms, validation,
// theming).
//
// It is a subpackage so huh's dependency tree is only pulled in by CLIs that
// choose this renderer.
package huh

import (
	"strings"
	"time"

	"github.com/charmbracelet/huh"

	"go.ralva.dev/lib/term"
	"go.ralva.dev/lib/term/form"
	termformat "go.ralva.dev/lib/term/format"
)

// Form is a huh form built from term fields, plus the values and the
// resolution back to argv.
type Form struct {
	now    time.Time
	Form   *huh.Form
	texts  map[string]*string
	bools  map[string]*bool
	multis map[string]*[]string
	errs   map[string]error
	fields []*form.Field
	opts   Options
}

// Options tunes a form. Its zero value is the package default: every field left
// empty falls back to the default noted on it.
type Options struct {
	// Keys rebinds the form's navigation keys (default term.DefaultKeyMap).
	Keys *term.KeyMap
	// Theme replaces the huh theme derived from Colors.
	Theme *huh.Theme
	// HideStep, when set and true for a step's title, hides that step's group
	// so irrelevant fields drop out as other values change.
	HideStep func(step string) bool
	// Colors is the term theme the form is drawn in (default TokyoNight).
	Colors termformat.Theme
	// NoneLabel is the "leave unset" choice of an optional enum ("(none)").
	NoneLabel string
	// Redacted replaces a secret's value where argv is displayed ("***").
	Redacted string
	// DateHint follows a date field's help text ("(e.g. -1m, 2026-09-01)").
	DateHint string
	// FilterThreshold is how many options an enum needs before its select
	// becomes type-to-filter (8).
	FilterThreshold int
	// TextLines is how many lines a text-area field renders (5).
	TextLines int
	// SelectAlign is where a boolean field's Yes/No toggle sits relative to its
	// question (default termformat.SelectAlignLeft).
	SelectAlign termformat.SelectAlign
}

const (
	defaultFilterThreshold = 8
	defaultNoneLabel       = "(none)"
	defaultRedacted        = "***"
	defaultDateHint        = "(e.g. -1m, 2026-09-01)"
	defaultTextLines       = 5

	// multiSeparator joins a multi-select's values in Values and splits them
	// again in SetValue; the unit separator can't appear in an option.
	multiSeparator = "\x1f"
)

// withDefaults fills o's unset fields.
func (o Options) withDefaults() Options {
	if o.FilterThreshold <= 0 {
		o.FilterThreshold = defaultFilterThreshold
	}
	if o.NoneLabel == "" {
		o.NoneLabel = defaultNoneLabel
	}
	if o.Redacted == "" {
		o.Redacted = defaultRedacted
	}
	if o.DateHint == "" {
		o.DateHint = defaultDateHint
	}
	if o.TextLines <= 0 {
		o.TextLines = defaultTextLines
	}
	if o.Theme == nil {
		o.Theme = Theme(o.Colors)
	}

	return o
}

// New builds a huh form for fields with default options, resolving relative
// dates against now.
func New(fields []*form.Field, now time.Time) *Form { return NewWith(fields, now, Options{}) }

// NewWith is New with explicit options.
func NewWith(fields []*form.Field, now time.Time, opts Options) *Form {
	f := &Form{
		opts:   opts.withDefaults(),
		fields: fields,
		texts:  make(map[string]*string, len(fields)),
		bools:  make(map[string]*bool, len(fields)),
		multis: make(map[string]*[]string),
		errs:   make(map[string]error),
		now:    now,
	}
	f.rebuild()
	return f
}

// rebuild constructs the huh form over the field values entered so far, so a
// Reset keeps what the user typed. The widgets are rebuilt rather than reused
// because a huh form that has completed cannot be returned to editing.
func (f *Form) rebuild() {
	f.Form = huh.NewForm(f.buildGroups()...).WithTheme(f.opts.Theme)
	if f.opts.Keys != nil {
		f.Form = f.Form.WithKeyMap(KeyMap(*f.opts.Keys))
	}
}

// SetError records a server-side validation error against the field named name
// (a form.Field.Name), so View shows it when the form is next rendered. A nil
// err is ignored; an unknown name is kept but never rendered.
func (f *Form) SetError(name string, err error) {
	if err == nil {
		return
	}
	if f.errs == nil {
		f.errs = make(map[string]error)
	}
	f.errs[name] = err
}

// ClearErrors drops every recorded server error. The session calls it before a
// fresh run so a previous failure's errors don't linger.
func (f *Form) ClearErrors() { clear(f.errs) }

// Reset rebuilds the form from the values entered so far, so it can be shown
// and edited again after a completed run. Recorded server errors are kept.
func (f *Form) Reset() { f.rebuild() }

// View renders the huh form followed by any recorded server errors, labeled
// with their field so the cause of a failed run is on the screen that produced
// it.
func (f *Form) View() string {
	view := f.Form.View()
	if len(f.errs) == 0 {
		return view
	}

	var b strings.Builder
	b.WriteString(view)
	for _, field := range f.fields {
		if err, ok := f.errs[field.Name]; ok {
			b.WriteString("\n" + f.opts.Colors.OrDefault().ErrorStyle().Render("✗ "+field.Label+": "+err.Error()))
		}
	}

	return b.String()
}

// SetValue presets a text-like field's value (a no-op for unknown names), for
// consumers that prefill a form from saved state.
func (f *Form) SetValue(name, value string) {
	if target, ok := f.multis[name]; ok {
		*target = nil
		if value != "" {
			*target = strings.Split(value, multiSeparator)
		}

		return
	}
	if target, ok := f.texts[name]; ok {
		*target = value
	}
}

// Values returns each text-like field's current value by name (a multi-select's
// values joined with a unit separator, which SetValue splits again), omitting
// secret fields so a caller can persist the result without leaking credentials. Bool
// fields are omitted too (their default is the seed on the next build).
func (f *Form) Values() map[string]string {
	out := make(map[string]string, len(f.texts)+len(f.multis))
	for _, field := range f.fields {
		if values, ok := f.multis[field.Name]; ok {
			out[field.Name] = strings.Join(*values, multiSeparator)

			continue
		}
		if field.Kind == form.KindBool || field.Kind == form.KindSecret {
			continue
		}
		if value, ok := f.texts[field.Name]; ok {
			out[field.Name] = *value
		}
	}

	return out
}

// Completed reports whether the form was submitted.
func (f *Form) Completed() bool { return f.Form.State == huh.StateCompleted }

// Aborted reports whether the form was abandoned.
func (f *Form) Aborted() bool { return f.Form.State == huh.StateAborted }
