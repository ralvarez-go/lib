package errkind

// Severity classifies an [Issue].
type Severity uint8

// Issue is a transport-neutral finding about one field or value. It is the
// shape a domain's own issue type, a problem+json FieldError and a
// protovalidate BadRequest all reduce to, so a transport renders it once.
//
// Pointer is an RFC 6901 JSON Pointer ("/amount"), Code a stable machine name
// and Message the human text.
type Issue struct {
	// Pointer is the RFC 6901 JSON Pointer of the offending field.
	Pointer string
	// Code is the stable machine name of the finding, e.g. "required".
	Code string
	// Message is the human-readable explanation.
	Message string
	// Severity is whether the finding invalidates the input.
	Severity Severity
}

// The severity levels, ordered so [SeverityError] is the zero value.
const (
	// SeverityError is a finding that makes the input invalid.
	SeverityError Severity = iota
	// SeverityWarning is a finding that does not, by itself, invalidate it.
	SeverityWarning
)

// String returns the stable name of s, or "unknown" for an unrecognized value.
func (s Severity) String() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	default:
		return "unknown"
	}
}

// HasErrors reports whether issues contains at least one error-severity
// finding.
func HasErrors(issues []Issue) bool {
	for _, i := range issues {
		if i.Severity == SeverityError {
			return true
		}
	}

	return false
}
