package ginkit_test

import (
	"encoding/json"
	"errors"
	"strings"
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

type lineItem struct {
	Name string `json:"name" binding:"required"`
}

type camelNested struct {
	FirstName string `json:"firstName" binding:"required"`
	Addr      struct {
		ZipCode string `json:"zipCode" binding:"required"`
	} `json:"addr"`
	Items   []lineItem `json:"items"     binding:"dive"`
	PerPage int        `                 binding:"min=1"    form:"per_page"`
}

type mapHolder struct {
	Tags map[string]lineItem `json:"tags" binding:"dive"`
}

type manyItems struct {
	Items []lineItem `json:"items" binding:"dive"`
}

type badParam struct {
	End string `json:"end" binding:"gte_date=Nope"`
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

func TestFormatValidationErrors_camelCaseAndNested(t *testing.T) {
	t.Parallel()
	ginkit.RegisterValidators()

	err := binding.Validator.ValidateStruct(&camelNested{
		Items: []lineItem{{Name: "ok"}, {}, {}},
	})
	got := ginkit.FormatValidationErrors(err)
	want := map[string]string{
		"firstName":     "required",
		"items[1].name": "required",
		"items[2].name": "required",
		"addr.zipCode":  "required",
		"per_page":      "must be at least 1",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("got[%q] = %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
}

func TestValidationProblemList_nestedPointers(t *testing.T) {
	t.Parallel()
	ginkit.RegisterValidators()

	err := binding.Validator.ValidateStruct(&camelNested{Items: []lineItem{{}}, PerPage: 1})
	p := ginkit.ValidationProblemList(err, 422)
	b, mErr := p.MarshalJSON()
	if mErr != nil {
		t.Fatal(mErr)
	}
	s := string(b)
	for _, ptr := range []string{`"/addr/zipCode"`, `"/firstName"`, `"/items/0/name"`} {
		if !strings.Contains(s, ptr) {
			t.Errorf("missing pointer %s in %s", ptr, s)
		}
	}
}

func TestGTEDate_missingParamFieldFailsClosed(t *testing.T) {
	t.Parallel()
	ginkit.RegisterValidators()

	if err := binding.Validator.ValidateStruct(&badParam{End: "2020-01-01"}); err == nil {
		t.Fatal("gte_date with a missing param field must not pass silently")
	}
	if err := binding.Validator.ValidateStruct(&badParam{}); err != nil {
		t.Fatalf("empty value still skipped: %v", err)
	}
}

func pointersOf(t *testing.T, err error) []string {
	t.Helper()
	p := ginkit.ValidationProblemList(err, 422)
	b, mErr := p.MarshalJSON()
	if mErr != nil {
		t.Fatal(mErr)
	}
	var doc struct {
		Errors []struct {
			Pointer string `json:"pointer"`
		} `json:"errors"`
	}
	if uErr := json.Unmarshal(b, &doc); uErr != nil {
		t.Fatal(uErr)
	}
	out := make([]string, 0, len(doc.Errors))
	for _, e := range doc.Errors {
		out = append(out, e.Pointer)
	}

	return out
}

func TestValidationProblemList_escapesMapKeys(t *testing.T) {
	t.Parallel()
	ginkit.RegisterValidators()

	err := binding.Validator.ValidateStruct(&mapHolder{Tags: map[string]lineItem{
		"a/b":   {},
		"c~d":   {},
		"e.f":   {},
		"g[0]h": {},
	}})
	got := strings.Join(pointersOf(t, err), " ")
	for _, want := range []string{"/tags/a~1b/name", "/tags/c~0d/name", "/tags/e.f/name", "/tags/g[0]h/name"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

func TestValidationErrors_CappedAtMax(t *testing.T) {
	t.Parallel()
	ginkit.RegisterValidators()

	err := binding.Validator.ValidateStruct(&manyItems{Items: make([]lineItem, ginkit.MaxValidationErrors*3)})
	if got := len(ginkit.FormatValidationErrors(err)); got != ginkit.MaxValidationErrors {
		t.Errorf("FormatValidationErrors len = %d, want %d", got, ginkit.MaxValidationErrors)
	}
	if got := len(pointersOf(t, err)); got != ginkit.MaxValidationErrors {
		t.Errorf("ValidationProblemList len = %d, want %d", got, ginkit.MaxValidationErrors)
	}
}
