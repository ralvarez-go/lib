package errkind_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"go.ralva.dev/lib/errkind"
)

// validationError is a stand-in for a domain's own validation error: it
// carries its findings in the neutral shape.
type validationError struct{}

func (validationError) Error() string { return "validation failed" }

func (validationError) ValidationIssues() []errkind.Issue {
	return []errkind.Issue{
		{Pointer: "/name", Code: "required", Message: "name is required", Severity: errkind.SeverityError},
	}
}

func TestClassOf(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		status int
		kind   errkind.Kind
		retry  bool
	}{
		{"not_found", http.StatusNotFound, errkind.KindNotFound, false},
		{"invalid", http.StatusUnprocessableEntity, errkind.KindInvalid, false},
		{"conflict", http.StatusConflict, errkind.KindConflict, false},
		{"forbidden", http.StatusForbidden, errkind.KindForbidden, false},
		{"unauthenticated", http.StatusUnauthorized, errkind.KindUnauthenticated, false},
		{"unavailable", http.StatusServiceUnavailable, errkind.KindUnavailable, true},
		{"precondition_failed", http.StatusPreconditionFailed, errkind.KindPrecondition, false},
		{"unknown", http.StatusInternalServerError, errkind.KindUnknown, false},
		{"unknown", http.StatusInternalServerError, errkind.Kind(200), false},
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
	err := errkind.New(errkind.KindNotFound, cause)

	if !errors.Is(err, errkind.ErrNotFound) {
		t.Error("New(KindNotFound) is not ErrNotFound")
	}
	if errors.Is(err, errkind.ErrConflict) {
		t.Error("New(KindNotFound) matches ErrConflict")
	}
	if !errors.Is(err, cause) {
		t.Error("Unwrap does not expose the cause")
	}
	if !errors.Is(errkind.New(errkind.KindPrecondition, cause), errkind.ErrPrecondition) {
		t.Error("New(KindPrecondition) is not ErrPrecondition")
	}
	if errkind.New(errkind.KindNotFound, nil) != nil {
		t.Error("New with a nil cause is not nil")
	}
}

func TestInvalid(t *testing.T) {
	t.Parallel()

	if errkind.Invalid(nil) != nil {
		t.Error("Invalid(nil) is not nil")
	}
	warnings := []errkind.Issue{{Severity: errkind.SeverityWarning, Message: "w"}}
	if errkind.Invalid(warnings) != nil {
		t.Error("Invalid with only warnings is not nil")
	}
	err := errkind.Invalid([]errkind.Issue{
		{Pointer: "/amount", Code: "required", Message: "amount is required", Severity: errkind.SeverityError},
	})
	k, ok := errkind.KindOf(err)
	if !ok || k != errkind.KindInvalid {
		t.Fatalf("KindOf = %v, %v, want KindInvalid", k, ok)
	}
	if got := errkind.IssuesOf(err); len(got) != 1 || got[0].Pointer != "/amount" {
		t.Errorf("IssuesOf = %+v, want one issue on /amount", got)
	}
}

func TestKindOfUnclassified(t *testing.T) {
	t.Parallel()

	if _, ok := errkind.KindOf(nil); ok {
		t.Error("KindOf(nil) reports a typed error")
	}
	if _, ok := errkind.KindOf(errors.New("plain")); ok {
		t.Error("KindOf(plain) reports a typed error")
	}
}

func TestClassifierWrap(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("movement not found")
	classify := errkind.NewClassifier(errkind.Rule{Is: sentinel, Kind: errkind.KindNotFound})

	t.Run("rule match", func(t *testing.T) {
		t.Parallel()

		k, ok := errkind.KindOf(classify.Wrap(fmt.Errorf("%w: movement", sentinel)))
		if !ok || k != errkind.KindNotFound {
			t.Fatalf("KindOf = %v, %v, want KindNotFound", k, ok)
		}
	})

	t.Run("issue carrier", func(t *testing.T) {
		t.Parallel()

		wrapped := classify.Wrap(validationError{})
		if k, _ := errkind.KindOf(wrapped); k != errkind.KindInvalid {
			t.Fatalf("KindOf = %v, want KindInvalid", k)
		}
		if got := errkind.IssuesOf(wrapped); len(got) != 1 {
			t.Fatalf("IssuesOf = %+v, want one issue", got)
		}
	})

	t.Run("already typed", func(t *testing.T) {
		t.Parallel()

		typed := errkind.New(errkind.KindConflict, sentinel)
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

func TestSeverityString(t *testing.T) {
	t.Parallel()

	cases := []struct {
		severity errkind.Severity
		want     string
	}{
		{errkind.SeverityError, "error"},
		{errkind.SeverityWarning, "warning"},
		{errkind.Severity(99), "unknown"},
	}
	for _, c := range cases {
		if got := c.severity.String(); got != c.want {
			t.Errorf("Severity(%d).String() = %q, want %q", c.severity, got, c.want)
		}
	}
}
