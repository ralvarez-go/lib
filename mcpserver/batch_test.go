package mcpserver_test

import (
	"errors"
	"slices"
	"testing"

	"go.ralva.dev/lib/mcpserver"
)

func TestRunBatchKeepsOrderAndPartialFailure(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")
	got := mcpserver.RunBatch([]int{1, 2, 3}, func(n int) (string, error) {
		if n == 2 {
			return "", boom
		}

		return string(rune('a' + n)), nil //nolint:gosec // test fixture with values 1..3
	})

	if got.Succeeded != 2 || got.Failed != 1 || len(got.Results) != 3 {
		t.Fatalf("result = %+v", got)
	}
	indexes := make([]int, 0, len(got.Results))
	for _, res := range got.Results {
		indexes = append(indexes, res.Index)
	}
	if !slices.Equal(indexes, []int{0, 1, 2}) {
		t.Errorf("indexes = %v, want input order", indexes)
	}
	if !got.Results[0].OK || got.Results[0].Value == nil || *got.Results[0].Value != "b" {
		t.Errorf("first = %+v", got.Results[0])
	}
	if got.Results[1].OK || got.Results[1].Error != "boom" {
		t.Errorf("second = %+v", got.Results[1])
	}
	if !got.Results[2].OK || got.Results[2].Value == nil || *got.Results[2].Value != "d" {
		t.Errorf("third = %+v", got.Results[2])
	}
}

func TestCheckForms(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		wantErr   error
		name      string
		items     int
		hasSingle bool
	}{
		{name: "single", hasSingle: true},
		{name: "batch", items: 2},
		{name: "both", hasSingle: true, items: 2, wantErr: mcpserver.ErrBothForms},
		{name: "neither", wantErr: mcpserver.ErrNoForm},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := mcpserver.CheckForms(tc.hasSingle, tc.items)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("CheckForms(%v, %d) = %v, want %v", tc.hasSingle, tc.items, err, tc.wantErr)
			}
		})
	}
}

func TestUnionInputSchemaBranches(t *testing.T) {
	t.Parallel()

	type input struct {
		WorkspaceID string `json:"workspace_id,omitempty"`
		Date        string `json:"date"`
		Items       []struct {
			Date string `json:"date"`
		} `json:"items,omitempty"`
	}

	schema, err := mcpserver.UnionInputSchema[input]()
	if err != nil {
		t.Fatalf("UnionInputSchema: %v", err)
	}
	if schema.Required != nil {
		t.Errorf("top-level required = %v, want none", schema.Required)
	}
	if len(schema.OneOf) != 2 {
		t.Fatalf("oneOf branches = %d, want 2", len(schema.OneOf))
	}
	if !slices.Equal(schema.OneOf[0].Required, []string{"date"}) {
		t.Errorf("single branch required = %v", schema.OneOf[0].Required)
	}
	if !slices.Equal(schema.OneOf[1].Required, []string{"items"}) {
		t.Errorf("items branch required = %v", schema.OneOf[1].Required)
	}
	items := schema.Properties["items"]
	if items == nil || items.MinItems == nil || *items.MinItems != 1 {
		t.Errorf("items schema = %+v, want minItems 1", items)
	}
}
