package corekit_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/ralvarezdev/corekit"
)

// validationError is a stand-in for a domain's own validation error: it
// carries its findings in the neutral shape.
type validationError struct{}

func (validationError) Error() string { return "validation failed" }

func (validationError) ValidationIssues() []corekit.Issue {
	return []corekit.Issue{
		{Pointer: "/name", Code: "required", Message: "name is required", Severity: corekit.SeverityError},
	}
}

func TestClassOf(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		status int
		kind   corekit.Kind
		retry  bool
	}{
		{"not_found", http.StatusNotFound, corekit.KindNotFound, false},
		{"invalid", http.StatusUnprocessableEntity, corekit.KindInvalid, false},
		{"conflict", http.StatusConflict, corekit.KindConflict, false},
		{"forbidden", http.StatusForbidden, corekit.KindForbidden, false},
		{"unauthenticated", http.StatusUnauthorized, corekit.KindUnauthenticated, false},
		{"unavailable", http.StatusServiceUnavailable, corekit.KindUnavailable, true},
		{"precondition_failed", http.StatusPreconditionFailed, corekit.KindPrecondition, false},
		{"unknown", http.StatusInternalServerError, corekit.KindUnknown, false},
		{"unknown", http.StatusInternalServerError, corekit.Kind(200), false},
	}
	for _, c := range cases {
		if got := c.kind.HTTPStatus(); got != c.status {
			t.Errorf("%v HTTPStatus = %d, want %d", c.kind, got, c.status)
		}
		if got := c.kind.String(); got != c.name {
			t.Errorf("Kind(%d) name = %q, want %q", c.kind, got, c.name)
		}
		if got := c.kind.Retryable(); got != c.retry {
			t.Errorf("%v Retryable = %v, want %v", c.kind, got, c.retry)
		}
	}
}

func TestErrorIsSentinels(t *testing.T) {
	t.Parallel()

	cause := errors.New("boom")
	err := corekit.New(corekit.KindNotFound, cause)

	if !errors.Is(err, corekit.ErrNotFound) {
		t.Error("New(KindNotFound) is not ErrNotFound")
	}
	if errors.Is(err, corekit.ErrConflict) {
		t.Error("New(KindNotFound) matches ErrConflict")
	}
	if !errors.Is(err, cause) {
		t.Error("Unwrap does not expose the cause")
	}
	if !errors.Is(corekit.New(corekit.KindPrecondition, cause), corekit.ErrPrecondition) {
		t.Error("New(KindPrecondition) is not ErrPrecondition")
	}
	if corekit.New(corekit.KindNotFound, nil) != nil {
		t.Error("New with a nil cause is not nil")
	}
}

func TestInvalid(t *testing.T) {
	t.Parallel()

	if corekit.Invalid(nil) != nil {
		t.Error("Invalid(nil) is not nil")
	}
	warnings := []corekit.Issue{{Severity: corekit.SeverityWarning, Message: "w"}}
	if corekit.Invalid(warnings) != nil {
		t.Error("Invalid with only warnings is not nil")
	}
	err := corekit.Invalid([]corekit.Issue{
		{Pointer: "/amount", Code: "required", Message: "amount is required", Severity: corekit.SeverityError},
	})
	k, ok := corekit.KindOf(err)
	if !ok || k != corekit.KindInvalid {
		t.Fatalf("KindOf = %v, %v, want KindInvalid", k, ok)
	}
	if got := corekit.IssuesOf(err); len(got) != 1 || got[0].Pointer != "/amount" {
		t.Errorf("IssuesOf = %+v, want one issue on /amount", got)
	}
}

func TestKindOfUnclassified(t *testing.T) {
	t.Parallel()

	if _, ok := corekit.KindOf(nil); ok {
		t.Error("KindOf(nil) reports a typed error")
	}
	if _, ok := corekit.KindOf(errors.New("plain")); ok {
		t.Error("KindOf(plain) reports a typed error")
	}
}

func TestClassifierWrap(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("movement not found")
	classify := corekit.NewClassifier(corekit.Rule{Is: sentinel, Kind: corekit.KindNotFound})

	t.Run("rule match", func(t *testing.T) {
		t.Parallel()

		k, ok := corekit.KindOf(classify.Wrap(fmt.Errorf("%w: movement", sentinel)))
		if !ok || k != corekit.KindNotFound {
			t.Fatalf("KindOf = %v, %v, want KindNotFound", k, ok)
		}
	})

	t.Run("issue carrier", func(t *testing.T) {
		t.Parallel()

		wrapped := classify.Wrap(validationError{})
		if k, _ := corekit.KindOf(wrapped); k != corekit.KindInvalid {
			t.Fatalf("KindOf = %v, want KindInvalid", k)
		}
		if got := corekit.IssuesOf(wrapped); len(got) != 1 {
			t.Fatalf("IssuesOf = %+v, want one issue", got)
		}
	})

	t.Run("already typed", func(t *testing.T) {
		t.Parallel()

		typed := corekit.New(corekit.KindConflict, sentinel)
		//nolint:errorlint // identity is the point: an already-typed error is returned unchanged
		if classify.Wrap(typed) != typed {
			t.Error("an already-typed error was rewritten")
		}
	})

	t.Run("unclassified passthrough", func(t *testing.T) {
		t.Parallel()

		plain := errors.New("plain")
		//nolint:errorlint // identity is the point: an unclassified error is returned unchanged
		if classify.Wrap(plain) != plain {
			t.Error("an unclassified error was not returned as is")
		}
		if classify.Wrap(nil) != nil {
			t.Error("Wrap(nil) is not nil")
		}
	})
}
