package restkit_test

import (
	"math"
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

func TestPageSize_overMax_lenientClampsStrictRejects(t *testing.T) {
	t.Parallel()

	if got := restkit.PageSize("500", 20, 100); got != 100 {
		t.Errorf("PageSize over max = %d, want clamp to 100", got)
	}
	if got := restkit.PageSize("99999999999999999999", 20, 100); got != 20 {
		t.Errorf("PageSize overflowing int = %d, want default 20", got)
	}
	if _, err := restkit.PageSizeStrict("500", 20, 100); err == nil {
		t.Error("PageSizeStrict over max: want an error")
	}
}

func TestClampPageSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		n        int
		def, max int
		want     int
	}{
		{name: "zero is the default", n: 0, def: 50, max: 200, want: 50},
		{name: "negative is the default", n: -7, def: 50, max: 200, want: 50},
		{name: "within range", n: 20, def: 50, max: 200, want: 20},
		{name: "at the cap", n: 200, def: 50, max: 200, want: 200},
		{name: "over the cap", n: 201, def: 50, max: 200, want: 200},
		{name: "far over the cap", n: math.MaxInt, def: 50, max: 200, want: 200},
		{name: "max <= 0 means no cap", n: 999, def: 50, max: 0, want: 999},
		{name: "negative max means no cap", n: 999, def: 50, max: -1, want: 999},
		{name: "min value is the default", n: math.MinInt, def: 50, max: 200, want: 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := restkit.ClampPageSize(tt.n, tt.def, tt.max); got != tt.want {
				t.Fatalf("ClampPageSize(%d, %d, %d) = %d, want %d", tt.n, tt.def, tt.max, got, tt.want)
			}
		})
	}
}
