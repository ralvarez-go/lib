package termkit

// FieldError marks a run failure as caused by one form field, so the session
// can show it on that field and reopen the form with the values kept. Field is
// a flag name ("profile") or a positional's form name ("arg:id"); both match
// form.Field.Name.
//
// A RunFunc returns one (or several, joined with errors.Join) to signal that
// the run failed because the user's input needs fixing, rather than because the
// command itself failed. Any other error keeps the session's usual behavior:
// a single error line back on the picker.
type FieldError struct {
	Err   error
	Field string
}

// multiUnwrapper is the error shape errors.Join returns (Go 1.20+): one error
// that unwraps to several. The standard library documents it without naming it,
// so this is the name the walk below uses.
type multiUnwrapper interface {
	Unwrap() []error
}

// unwrapper is the single-cause error shape fmt.Errorf("%w") and Unwrap return.
type unwrapper interface {
	Unwrap() error
}

// NewFieldError marks err as caused by the form field named field (a flag name
// or a positional's form name, "arg:id" — both match form.Field.Name), so a
// session shows it on that field instead of dropping back to the picker.
func NewFieldError(field string, err error) *FieldError {
	return &FieldError{Field: field, Err: err}
}

// Error implements error, reporting the underlying message.
func (e *FieldError) Error() string {
	switch {
	case e == nil:
		return "field error"
	case e.Err == nil:
		return e.Field + ": invalid value"
	default:
		return e.Err.Error()
	}
}

// Unwrap exposes the underlying error to errors.Is and errors.As.
func (e *FieldError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Err
}

// FieldErrors returns every *FieldError in err's chain, in the order they
// appear, so a run that reports several bad fields at once (via errors.Join or
// a wrapping fmt.Errorf with %w) can be routed field by field. It returns nil
// when err carries no FieldError.
func FieldErrors(err error) []FieldError {
	var found []FieldError
	collectFieldErrors(err, &found)

	return found
}

// collectFieldErrors walks err's unwrap tree, appending every *FieldError.
func collectFieldErrors(err error, found *[]FieldError) {
	if err == nil {
		return
	}

	//nolint:errorlint // the walk below unwraps wrapped errors itself
	if fieldErr, ok := err.(*FieldError); ok && fieldErr != nil {
		*found = append(*found, *fieldErr)
	}

	//nolint:errorlint // the walk below unwraps wrapped errors itself
	switch unwrapped := err.(type) {
	case multiUnwrapper:
		for _, inner := range unwrapped.Unwrap() {
			collectFieldErrors(inner, found)
		}
	case unwrapper:
		collectFieldErrors(unwrapped.Unwrap(), found)
	}
}
