package restkit_test

import (
	"testing"

	"github.com/ralvarezdev/restkit"
)

func TestPageSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		raw      string
		def, max int
		want     int
	}{
		{name: "empty is the default", raw: "", def: 50, max: 100, want: 50},
		{name: "parsed", raw: "20", def: 50, max: 100, want: 20},
		{name: "clamped to max", raw: "999", def: 50, max: 100, want: 100},
		{name: "zero is the default", raw: "0", def: 50, max: 100, want: 50},
		{name: "negative is the default", raw: "-3", def: 50, max: 100, want: 50},
		{name: "unparsable is the default", raw: "abc", def: 50, max: 100, want: 50},
		{name: "max <= 0 means no cap", raw: "999", def: 50, max: 0, want: 999},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := restkit.PageSize(tt.raw, tt.def, tt.max); got != tt.want {
				t.Fatalf("PageSize(%q, %d, %d) = %d, want %d", tt.raw, tt.def, tt.max, got, tt.want)
			}
		})
	}
}

func TestPageNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		def  int
		want int
	}{
		{name: "empty is the default", raw: "", def: 1, want: 1},
		{name: "parsed", raw: "3", def: 1, want: 3},
		{name: "zero is the default", raw: "0", def: 1, want: 1},
		{name: "negative is the default", raw: "-2", def: 1, want: 1},
		{name: "unparsable is the default", raw: "x", def: 4, want: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := restkit.PageNumber(tt.raw, tt.def); got != tt.want {
				t.Fatalf("PageNumber(%q, %d) = %d, want %d", tt.raw, tt.def, got, tt.want)
			}
		})
	}
}

func TestPageSizeStrict(t *testing.T) {
	t.Parallel()

	if _, err := restkit.PageSizeStrict("", 20, 100); err != nil {
		t.Errorf("empty: %v", err)
	}
	if got, err := restkit.PageSizeStrict("20", 20, 100); err != nil || got != 20 {
		t.Errorf("valid = %d, %v", got, err)
	}
	for _, raw := range []string{"0", "-1", "101", "abc"} {
		if _, err := restkit.PageSizeStrict(raw, 20, 100); err == nil {
			t.Errorf("PageSizeStrict(%q): want an error", raw)
		}
	}
}

func TestPageNumberStrict(t *testing.T) {
	t.Parallel()

	if got, err := restkit.PageNumberStrict("", 1); err != nil || got != 1 {
		t.Errorf("empty = %d, %v; want 1, nil", got, err)
	}
	if got, err := restkit.PageNumberStrict("5", 1); err != nil || got != 5 {
		t.Errorf("valid = %d, %v", got, err)
	}
	for _, raw := range []string{"0", "-2", "x"} {
		if _, err := restkit.PageNumberStrict(raw, 1); err == nil {
			t.Errorf("PageNumberStrict(%q): want an error", raw)
		}
	}
}
