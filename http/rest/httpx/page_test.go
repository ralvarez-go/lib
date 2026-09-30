package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ralvarezdev/restkit/httpx"
)

func TestQueryPageSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		url  string
		raw  string
		want int
	}{
		{name: "missing", url: "/x", raw: "limit", want: 50},
		{name: "parsed", url: "/x?limit=20", raw: "limit", want: 20},
		{name: "clamped", url: "/x?limit=999", raw: "limit", want: 100},
		{name: "malformed", url: "/x?limit=abc", raw: "limit", want: 50},
		{name: "custom name", url: "/x?per_page=10", raw: "per_page", want: 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.url, http.NoBody)
			if got := httpx.QueryPageSize(r, tt.raw, 50, 100); got != tt.want {
				t.Fatalf("QueryPageSize(%s) = %d, want %d", tt.raw, got, tt.want)
			}
		})
	}
}

func TestQueryPageNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		url  string
		want int
	}{
		{name: "missing", url: "/x", want: 1},
		{name: "parsed", url: "/x?page=3", want: 3},
		{name: "zero", url: "/x?page=0", want: 1},
		{name: "malformed", url: "/x?page=x", want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.url, http.NoBody)
			if got := httpx.QueryPageNumber(r, "page", 1); got != tt.want {
				t.Fatalf("QueryPageNumber(page) = %d, want %d", got, tt.want)
			}
		})
	}
}
