package ginkit_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/gin-gonic/gin/binding"

	"github.com/ralvarezdev/ginkit"
)

type dates struct {
	Start string `json:"start_date" binding:"omitempty,iso_date"`
	End   string `json:"end_date"   binding:"omitempty,iso_date,gte_date=Start"`
	Kind  string `json:"kind"       binding:"required,oneof=a b"`
	Size  int    `json:"per_page"   binding:"min=1,max=10"`
}

// TestRegisterValidators_ConcurrentCallsAreSafe guards the shared gin
// validator: RegisterValidators mutates a process-global instance, so
// concurrent calls must not race. Run under -race to be meaningful.
func TestRegisterValidators_ConcurrentCallsAreSafe(t *testing.T) {
	t.Parallel()

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(ginkit.RegisterValidators)
	}
	wg.Wait()
}

func TestFormatValidationErrors(t *testing.T) {
	t.Parallel()
	ginkit.RegisterValidators()

	err := binding.Validator.ValidateStruct(&dates{
		Start: "nope", End: "2020-01-01", Kind: "c", Size: 0,
	})
	got := ginkit.FormatValidationErrors(err)
	want := map[string]string{
		"start_date": "must be a valid date (YYYY-MM-DD)",
		"end_date":   "must be on or after Start",
		"kind":       "must be one of: a, b",
		"per_page":   "must be at least 1",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("errors[%q] = %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("errors = %v, want exactly %v", got, want)
	}
}

func TestGTEDate(t *testing.T) {
	t.Parallel()
	ginkit.RegisterValidators()

	err := binding.Validator.ValidateStruct(&dates{
		Start: "2020-02-01", End: "2020-01-01", Kind: "a", Size: 5,
	})
	got := ginkit.FormatValidationErrors(err)
	if got["end_date"] != "must be on or after Start" {
		t.Errorf("errors = %v", got)
	}

	if err := binding.Validator.ValidateStruct(&dates{
		Start: "2020-01-01", End: "2020-01-01", Kind: "a", Size: 5,
	}); err != nil {
		t.Errorf("equal dates rejected: %v", err)
	}
}

func TestFormatValidationErrors_PlainError(t *testing.T) {
	t.Parallel()
	got := ginkit.FormatValidationErrors(errors.New("boom"))
	if len(got) != 1 || got["_"] != "boom" {
		t.Errorf("errors = %v", got)
	}
}
