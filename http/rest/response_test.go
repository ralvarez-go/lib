package restkit_test

import (
	"encoding/json"
	"testing"

	"github.com/ralvarezdev/restkit"
)

// The wire format is a contract with existing clients (web frontend, CLI, MCP
// server). These golden strings pin it byte for byte; change them only with a
// deliberate, versioned API change.
func TestResponse_wireFormat(t *testing.T) {
	t.Parallel()

	next := "abc"
	tests := []struct {
		in   any
		name string
		want string
	}{
		{
			name: "ok",
			in:   restkit.Response[map[string]int]{Status: 200, Data: map[string]int{"n": 1}},
			want: `{"data":{"n":1},"status":200}`,
		},
		{
			name: "error has null data and no errors map",
			in:   restkit.Response[any]{Status: 404, Message: "not found"},
			want: `{"data":null,"message":"not found","status":404}`,
		},
		{
			name: "validation",
			in: restkit.Response[any]{
				Status: 400, Message: "validation failed", Errors: map[string]string{"email": "required"},
			},
			want: `{"data":null,"errors":{"email":"required"},"message":"validation failed","status":400}`,
		},
		{
			name: "cursor list",
			in:   restkit.Response[[]int]{Status: 200, Data: []int{1}, Meta: restkit.NewCursorMeta(&next)},
			want: `{"data":[1],"meta":{"nextCursor":"abc","hasMore":true},"status":200}`,
		},
		{
			name: "last cursor page",
			in:   restkit.Response[[]int]{Status: 200, Data: []int{}, Meta: restkit.NewCursorMeta(nil)},
			want: `{"data":[],"meta":{"hasMore":false},"status":200}`,
		},
		{
			name: "offset list",
			in:   restkit.Response[[]int]{Status: 200, Data: []int{1}, Meta: restkit.NewOffsetMeta(45, 2, 20)},
			want: `{"data":[1],"meta":{"total":45,"page":2,"perPage":20,"totalPages":3,"offset":20},"status":200}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := json.Marshal(tc.in)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("wire format changed\n got: %s\nwant: %s", got, tc.want)
			}
		})
	}
}

func TestNewOffsetMeta_zeroPerPage(t *testing.T) {
	t.Parallel()

	m := restkit.NewOffsetMeta(10, 1, 0)
	if m.TotalPages != 0 {
		t.Fatalf("TotalPages = %d, want 0", m.TotalPages)
	}
}
