package problem_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ralvarezdev/restkit/problem"
)

func TestFromStatus(t *testing.T) {
	t.Parallel()

	p := problem.FromStatus(http.StatusNotFound, "order 7 not found")
	got, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"about:blank","title":"Not Found","detail":"order 7 not found","status":404}`
	if string(got) != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

func TestMarshal_flattensExtensions(t *testing.T) {
	t.Parallel()

	p := problem.FromStatus(http.StatusBadRequest, "validation failed").
		WithErrors(map[string]string{"email": "required"}).
		WithExt("correlation_id", "req_1").
		WithExt("title", "ignored: collides with a standard member")

	got, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"about:blank","title":"Bad Request","detail":"validation failed","status":400,` +
		`"correlation_id":"req_1","errors":{"email":"required"}}`
	if string(got) != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

func TestMarshal_extensionOnly(t *testing.T) {
	t.Parallel()

	got, err := json.Marshal(problem.Problem{}.WithExt("k", 1))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"k":1}` {
		t.Fatalf("got %s", got)
	}
}

func TestUnmarshal_keepsUnknownMembers(t *testing.T) {
	t.Parallel()

	in := `{"type":"https://e.io/x","title":"T","status":409,"detail":"d","instance":"/a",` +
		`"errors":{"f":"bad"},"future_member":[1,2]}`
	var p problem.Problem
	if err := json.Unmarshal([]byte(in), &p); err != nil {
		t.Fatal(err)
	}
	if p.Type != "https://e.io/x" || p.Status != 409 || p.Instance != "/a" {
		t.Fatalf("standard members wrong: %+v", p)
	}
	if got := p.Fields(); got["f"] != "bad" {
		t.Fatalf("Fields() = %v", got)
	}
	if _, ok := p.Ext["future_member"]; !ok {
		t.Fatal("unknown member was dropped")
	}
	if _, ok := p.Ext["type"]; ok {
		t.Fatal("standard member leaked into Ext")
	}
}

func TestFields(t *testing.T) {
	t.Parallel()

	if problem.FromStatus(400, "").Fields() != nil {
		t.Fatal("no errors member must yield nil")
	}
	p := problem.Problem{}.WithExt("errors", []any{"not", "a", "map"})
	if p.Fields() != nil {
		t.Fatal("non-map errors member must yield nil")
	}
}

func TestError(t *testing.T) {
	t.Parallel()

	if got := problem.FromStatus(500, "boom").Error(); got != "problem: 500: boom" {
		t.Fatalf("got %q", got)
	}
	if got := (problem.Problem{Title: "T", Status: 400}).Error(); got != "problem: 400: T" {
		t.Fatalf("got %q", got)
	}
}
