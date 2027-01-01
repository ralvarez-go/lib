package outbox

import "errors"

// ErrNotInTx is returned by a Writer when the context carries no transaction, so a
// mis-wired caller fails loudly instead of appending outside its state change.
var ErrNotInTx = errors.New("outbox: no transaction in the context")

// permanentError marks a failure no retry can fix.
type permanentError struct {
	err error
}

// Error implements error.
func (e *permanentError) Error() string {
	return e.err.Error()
}

// Unwrap returns the cause.
func (e *permanentError) Unwrap() error {
	return e.err
}

// IsPermanent reports that retrying cannot succeed. It is the same method the email
// and webpush libraries use, so one check classifies every sender's failure.
func (e *permanentError) IsPermanent() bool {
	return true
}

// Permanent wraps err so the outbox does not retry it forever. Permanent(nil) is nil.
func Permanent(err error) error {
	if err == nil {
		return nil
	}

	return &permanentError{err: err}
}

// permanentClassifier is implemented by errors that report whether retrying is
// pointless, matching the method email and webpush expose.
type permanentClassifier interface {
	IsPermanent() bool
}

// IsPermanent reports whether err, anywhere in its chain, says retrying is pointless:
// a Permanent error or any error with an IsPermanent() bool method returning true.
func IsPermanent(err error) bool {
	var classified permanentClassifier

	return errors.As(err, &classified) && classified.IsPermanent()
}
