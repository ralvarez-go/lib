package termkit

import (
	"errors"
	"fmt"
	"testing"
)

func TestFieldErrorCarriesAndUnwraps(t *testing.T) {
	t.Parallel()

	cause := errors.New("no such profile")
	err := &FieldError{Field: "profile", Err: cause}

	if got := err.Error(); got != "no such profile" {
		t.Fatalf("Error() = %q", got)
	}
	if !errors.Is(err, cause) {
		t.Fatal("FieldError should unwrap to its cause")
	}

	var target *FieldError
	if !errors.As(err, &target) || target.Field != "profile" {
		t.Fatalf("errors.As = %+v", target)
	}
}

func TestFieldErrorWithNoCause(t *testing.T) {
	t.Parallel()

	err := &FieldError{Field: "profile"}
	if got := err.Error(); got != "profile: invalid value" {
		t.Fatalf("Error() = %q", got)
	}
}

func TestFieldErrorsCollectsWrappedAndJoined(t *testing.T) {
	t.Parallel()

	first := &FieldError{Field: "profile", Err: errors.New("bad profile")}
	second := &FieldError{Field: "from", Err: errors.New("bad date")}
	joined := fmt.Errorf("run report: %w", errors.Join(first, second))

	got := FieldErrors(joined)
	if len(got) != 2 {
		t.Fatalf("FieldErrors = %+v, want 2", got)
	}
	if got[0].Field != "profile" || got[1].Field != "from" {
		t.Fatalf("order = %q, %q", got[0].Field, got[1].Field)
	}
}

func TestFieldErrorsIgnoresOtherErrors(t *testing.T) {
	t.Parallel()

	if got := FieldErrors(errors.New("boom")); got != nil {
		t.Fatalf("plain error = %+v, want nil", got)
	}
	if got := FieldErrors(nil); got != nil {
		t.Fatalf("nil = %+v, want nil", got)
	}
}

func TestNewFieldError(t *testing.T) {
	t.Parallel()

	cause := errors.New("bad value")
	fieldErr := NewFieldError("profile", cause)
	if fieldErr.Field != "profile" || !errors.Is(fieldErr, cause) {
		t.Fatalf("NewFieldError = %+v, want it to carry field and cause", fieldErr)
	}
}
