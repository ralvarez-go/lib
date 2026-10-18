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

func TestCatalog_FromStatus(t *testing.T) {
	t.Parallel()
	c := problem.Catalog{
		Prefix: "/problems/",
		Overrides: map[int]problem.Entry{
			http.StatusInternalServerError: {Slug: "internal-error", Title: "Internal Error"},
		},
	}

	got := c.FromStatus(http.StatusNotFound, "no such thing")
	if got.Type != "/problems/not-found" || got.Title != "Not Found" || got.Status != 404 ||
		got.Detail != "no such thing" {
		t.Fatalf("derived problem = %+v", got)
	}

	got = c.FromStatus(http.StatusInternalServerError, "")
	if got.Type != "/problems/internal-error" || got.Title != "Internal Error" {
		t.Fatalf("override problem = %+v", got)
	}
}

func TestCatalog_partialOverride(t *testing.T) {
	t.Parallel()
	c := problem.Catalog{
		Prefix: "urn:svc:problem:",
		Overrides: map[int]problem.Entry{
			http.StatusServiceUnavailable:  {Slug: "unavailable"},
			http.StatusUnprocessableEntity: {Title: "Invalid"},
		},
	}

	got := c.FromStatus(http.StatusServiceUnavailable, "")
	if got.Type != "urn:svc:problem:unavailable" || got.Title != "Service Unavailable" {
		t.Fatalf("slug-only override = %+v", got)
	}

	got = c.FromStatus(http.StatusUnprocessableEntity, "")
	if got.Type != "urn:svc:problem:unprocessable-content" && got.Type != "urn:svc:problem:unprocessable-entity" {
		t.Fatalf("title-only override type = %q", got.Type)
	}
	if got.Title != "Invalid" {
		t.Fatalf("title-only override title = %q", got.Title)
	}
}

func TestCatalog_Typed(t *testing.T) {
	t.Parallel()
	c := problem.Catalog{
		Prefix: "urn:svc:problem:",
		Overrides: map[int]problem.Entry{
			http.StatusForbidden: {Slug: "forbidden", Title: "Not allowed"},
		},
	}

	tests := []struct {
		name      string
		slug      string
		wantType  string
		wantTitle string
		status    int
	}{
		{
			name: "explicit slug", status: http.StatusForbidden, slug: "second-factor-required",
			wantType: "urn:svc:problem:second-factor-required", wantTitle: "Not allowed",
		},
		{
			name: "empty slug is the status type", status: http.StatusForbidden,
			wantType: "urn:svc:problem:forbidden", wantTitle: "Not allowed",
		},
		{
			name: "no override uses the status text", status: http.StatusServiceUnavailable,
			slug: "identity-unreachable", wantType: "urn:svc:problem:identity-unreachable",
			wantTitle: "Service Unavailable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := c.Typed(tt.status, tt.slug, "detail")
			want := problem.Problem{Type: tt.wantType, Title: tt.wantTitle, Status: tt.status, Detail: "detail"}
			if got.Type != want.Type || got.Title != want.Title || got.Status != want.Status ||
				got.Detail != want.Detail {
				t.Fatalf("Typed = %+v, want %+v", got, want)
			}
		})
	}
}

func TestCorrelationID(t *testing.T) {
	t.Parallel()
	p := problem.FromStatus(http.StatusBadRequest, "").WithCorrelationID("abc")
	if p.CorrelationID() != "abc" {
		t.Fatalf("CorrelationID() = %q", p.CorrelationID())
	}
	if got := problem.FromStatus(400, "").WithCorrelationID("").CorrelationID(); got != "" {
		t.Fatalf("empty id should not be set, got %q", got)
	}

	body, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var back problem.Problem
	if err := json.Unmarshal(body, &back); err != nil {
		t.Fatal(err)
	}
	if back.CorrelationID() != "abc" {
		t.Fatalf("round trip lost correlation_id: %s", body)
	}
}

func TestRedactServerError(t *testing.T) {
	t.Parallel()
	server := problem.FromStatus(http.StatusInternalServerError, "pq: connection refused")
	if got := server.RedactServerError(false); got.Detail != problem.ServerErrorDetail {
		t.Fatalf("5xx detail = %q, want redacted", got.Detail)
	}
	if got := server.RedactServerError(true); got.Detail != "pq: connection refused" {
		t.Fatalf("debug should keep detail, got %q", got.Detail)
	}
	client := problem.FromStatus(http.StatusBadRequest, "name is required")
	if got := client.RedactServerError(false); got.Detail != "name is required" {
		t.Fatalf("4xx detail must pass through, got %q", got.Detail)
	}
}

func TestFieldErrors_roundTrip(t *testing.T) {
	t.Parallel()
	want := []problem.FieldError{{Pointer: "#/age", Title: "must be positive"}, {Pointer: "#/name", Detail: "required"}}
	p := problem.FromStatus(http.StatusUnprocessableEntity, "").WithFieldErrors(want)
	if got := p.FieldErrors(); len(got) != 2 || got[0] != want[0] {
		t.Fatalf("FieldErrors() = %+v", got)
	}

	body, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var back problem.Problem
	if err := json.Unmarshal(body, &back); err != nil {
		t.Fatal(err)
	}
	got := back.FieldErrors()
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("decoded FieldErrors() = %+v from %s", got, body)
	}
	if back.Fields() != nil {
		t.Fatal("Fields() must stay nil for the list form")
	}
}
