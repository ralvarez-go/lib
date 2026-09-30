package ginkit

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

const (
	// Validation error messages.
	msgRequired = "required"
	msgMinValue = "must be at least "
	msgMaxValue = "must be at most "
	msgOneOf    = "must be one of: "
	msgISODate  = "must be a valid date (YYYY-MM-DD)"
	msgGTEDate  = "must be on or after "

	// Date format constant.
	dateFormatISO8601 = time.DateOnly

	// Validation tag names.
	tagRequired = "required"
	tagMin      = "min"
	tagMax      = "max"
	tagOneOf    = "oneof"
	tagISODate  = "iso_date"
	tagGTEDate  = "gte_date"
)

var registerOnce sync.Once

// RegisterValidators configures the shared gin validator instance. It must
// run before routes are registered, and is safe to call any number of times
// and from any goroutine: the instance is process-global, so the
// registration happens exactly once and later (or concurrent) callers wait
// for it to finish. That matters wherever several routers are built in one
// process, e.g. parallel tests each calling router.Register.
func RegisterValidators() {
	registerOnce.Do(registerValidators)
}

func registerValidators() {
	v, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		return
	}

	// Use wire names so validation error keys match what the client sends.
	v.RegisterTagNameFunc(wireName)

	// iso_date validates that a string parses as a YYYY-MM-DD date.
	_ = v.RegisterValidation(tagISODate, func(fl validator.FieldLevel) bool {
		s := fl.Field().String()
		if s == "" {
			return true
		}
		_, err := time.Parse(dateFormatISO8601, s)

		return err == nil
	})

	// gte_date validates that a date string is on or after another field's date string.
	// Lexicographic comparison is correct for YYYY-MM-DD format.
	_ = v.RegisterValidation(tagGTEDate, func(fl validator.FieldLevel) bool {
		end := fl.Field().String()
		if end == "" {
			return true
		}
		// A param naming a missing or non-string field is a misconfigured
		// tag: fail closed instead of comparing against a placeholder.
		param := reflect.Indirect(fl.Parent()).FieldByName(fl.Param())
		if !param.IsValid() || param.Kind() != reflect.String {
			return false
		}
		start := param.String()
		if start == "" {
			return true
		}

		return end >= start
	})
}

// wireName is the validator tag-name function: the json name when the field
// has one, else its form or uri name (query and path binding), else the Go
// field name in snake case. The json name is used verbatim, so camelCase tags
// stay camelCase.
func wireName(fld reflect.StructField) string {
	for _, key := range []string{"json", "form", "uri"} {
		name, _, _ := strings.Cut(fld.Tag.Get(key), ",")
		if name != "" && name != "-" {
			return name
		}
	}

	return toSnakeCase(fld.Name)
}

// FormatValidationErrors converts a validator.ValidationErrors value into a
// map of field path to human readable message, suitable for Response.Errors.
// Any other error yields a single "_" entry with its text.
//
// Keys are the wire names (see RegisterValidators) of the full path from the
// bound struct, e.g. "first_name", "addr.zipCode" or "items[0].name", so
// nested and indexed fields never collide. Wire names are used verbatim: a
// json tag "firstName" stays "firstName". RegisterValidators must have run
// for wire names to apply.
func FormatValidationErrors(err error) map[string]string {
	var ve validator.ValidationErrors
	if !errors.As(err, &ve) {
		return map[string]string{"_": err.Error()}
	}

	out := make(map[string]string, len(ve))
	for _, e := range ve {
		out[fieldPath(e)] = validationMessage(e)
	}

	return out
}

// fieldPath is the error's namespace without the root struct name.
func fieldPath(e validator.FieldError) string {
	if _, path, ok := strings.Cut(e.Namespace(), "."); ok {
		return path
	}

	return e.Field()
}

// toSnakeCase converts PascalCase field names to snake case, e.g. PerPage becomes per_page.
func toSnakeCase(s string) string {
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
	}

	return b.String()
}

func validationMessage(e validator.FieldError) string {
	switch e.Tag() {
	case tagRequired:
		return msgRequired
	case tagMin:
		return msgMinValue + e.Param()
	case tagMax:
		return msgMaxValue + e.Param()
	case tagOneOf:
		return msgOneOf + strings.ReplaceAll(e.Param(), " ", ", ")
	case tagISODate:
		return msgISODate
	case tagGTEDate:
		return msgGTEDate + e.Param()
	default:
		return e.Tag()
	}
}
