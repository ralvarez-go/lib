package mcpserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const batchItemsField = "items"

// ItemResult is one entry of a batch tool result, in input order. Value is a
// pointer so a zero value is still serialized when the item succeeded.
type ItemResult[T any] struct {
	Value *T     `json:"value,omitempty"`
	Error string `json:"error,omitempty"`
	Index int    `json:"index"`
	OK    bool   `json:"ok"`
}

// BatchResult is the envelope a tool returns when it runs in batch mode: one
// result per requested item plus the counts.
type BatchResult[T any] struct {
	Results   []ItemResult[T] `json:"results"`
	Succeeded int             `json:"succeeded"`
	Failed    int             `json:"failed"`
}

// ErrBothForms and ErrNoForm are the two union violations a batchable tool
// reports when it takes either its single-item fields or an items array.
var (
	ErrBothForms = errors.New("pass either the single-item fields or items, not both")
	ErrNoForm    = errors.New("pass the single-item fields or a non-empty items array")
)

// CheckForms validates the exactly-one-form rule: hasSingle says the tool's own
// fields were set, items is the length of the items array.
func CheckForms(hasSingle bool, items int) error {
	switch {
	case hasSingle && items > 0:
		return ErrBothForms
	case !hasSingle && items == 0:
		return ErrNoForm
	default:
		return nil
	}
}

// RunBatch calls fn once per item and keeps per-item errors without aborting
// the remaining items.
func RunBatch[Item, Out any](items []Item, fn func(Item) (Out, error)) BatchResult[Out] {
	out := BatchResult[Out]{Results: make([]ItemResult[Out], 0, len(items))}
	for index, item := range items {
		value, err := fn(item)
		if err != nil {
			out.Failed++
			out.Results = append(out.Results, ItemResult[Out]{Index: index, Error: err.Error()})
			continue
		}
		out.Succeeded++
		out.Results = append(out.Results, ItemResult[Out]{Index: index, OK: true, Value: &value})
	}

	return out
}

// UnionInputSchema builds the input schema of a tool that accepts either its
// single-item fields or an items array of full per-item payloads. The inferred
// properties and descriptions stay; only the required list moves into the two
// oneOf branches, and items gets minItems 1.
func UnionInputSchema[In any]() (*jsonschema.Schema, error) {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		return nil, fmt.Errorf("union input schema: %w", err)
	}
	single := make([]string, 0, len(schema.Required))
	for _, name := range schema.Required {
		if name != batchItemsField {
			single = append(single, name)
		}
	}
	schema.Required = nil
	if items, ok := schema.Properties[batchItemsField]; ok {
		one := 1
		items.MinItems = &one
	}
	schema.OneOf = []*jsonschema.Schema{
		{Types: []string{"object"}, Required: single},
		{Types: []string{"object"}, Required: []string{batchItemsField}},
	}

	return schema, nil
}

// NotifyProgress reports progress on the call's token, when the client asked
// for it. It is advisory: a notification failure is ignored.
func NotifyProgress(
	ctx context.Context, session *mcp.ServerSession, token any, done, total int,
) {
	if token == nil || session == nil {
		return
	}
	_ = session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
		ProgressToken: token,
		Message:       fmt.Sprintf("%d/%d", done, total),
		Progress:      float64(done),
		Total:         float64(total),
	})
}
