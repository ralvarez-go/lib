package errkind

import "errors"

// Rule maps a domain sentinel error to a [Kind]. The match is an errors.Is, so
// a domain's fmt.Errorf("%w: movement", domain.ErrNotFound) matches a rule on
// domain.ErrNotFound.
type Rule struct {
	// Is is the sentinel to match through errors.Is.
	Is error
	// Kind is the class the match maps to.
	Kind Kind
}

// IssueCarrier is an error that carries domain validation findings in the
// neutral [Issue] shape. A Classifier promotes it to a [KindInvalid] error, so
// a service keeps returning its own validation error while the transports see
// one typed shape.
type IssueCarrier interface {
	error
	// ValidationIssues returns the carried findings.
	ValidationIssues() []Issue
}

// Classifier turns domain errors into typed [Error]s. It carries the rules
// that are otherwise a duplicated switch in every transport.
type Classifier struct {
	rules []Rule
}

// NewClassifier returns a Classifier for the given rules.
func NewClassifier(rules ...Rule) *Classifier {
	return &Classifier{rules: rules}
}

// Wrap returns err as a typed [Error]: an error already typed, or an
// [IssueCarrier], is normalized; otherwise the first [Rule] whose Is matches
// classifies it; anything else is returned unchanged, so a caller can keep
// logging it as an unexpected failure.
func (c *Classifier) Wrap(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*Error](err); ok {
		return err
	}
	if carrier, ok := errors.AsType[IssueCarrier](err); ok {
		if issues := carrier.ValidationIssues(); len(issues) > 0 {
			return &Error{Kind: KindInvalid, Issues: issues, Err: err}
		}
	}
	for _, r := range c.rules {
		if errors.Is(err, r.Is) {
			return &Error{Kind: r.Kind, Err: err}
		}
	}

	return err
}
