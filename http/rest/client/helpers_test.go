package client_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"go.ralva.dev/restkit"
	"go.ralva.dev/restkit/client"
)

// TestHelpers pins the method helpers every app writes for itself otherwise:
// each one sends the right method and path, and List returns the metadata.
func TestHelpers(t *testing.T) {
	t.Parallel()

	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/one":
			if r.Method != http.MethodGet || r.URL.RawQuery != "q=1" {
				t.Errorf("one: %s %s", r.Method, r.URL)
			}
			writeJSON(w, 200, restkit.Response[map[string]string]{Status: 200, Data: map[string]string{"id": "1"}})
		case "/list":
			next := "abc"
			writeJSON(w, 200, restkit.Response[[]string]{
				Status: 200, Data: []string{"a", "b"}, Meta: restkit.NewCursorMeta(&next),
			})
		case "/create", "/update":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in["name"] != "x" {
				t.Errorf("%s body = %v", r.URL.Path, in)
			}
			writeJSON(w, 200, restkit.Response[map[string]string]{Status: 200, Data: map[string]string{"id": "2"}})
		case "/remove":
			if r.Method != http.MethodDelete {
				t.Errorf("remove: %s", r.Method)
			}
			writeJSON(w, 200, restkit.Response[any]{Status: 200})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}), client.Config{})

	one, err := client.Get[map[string]string](t.Context(), c, "/one", url.Values{"q": {"1"}})
	if err != nil || one["id"] != "1" {
		t.Fatalf("Get = %v, %v", one, err)
	}

	items, meta, err := client.List[string](t.Context(), c, "/list", nil)
	if err != nil || len(items) != 2 || meta == nil || meta.NextCursor == nil || *meta.NextCursor != "abc" {
		t.Fatalf("List = %v, %v, %v", items, meta, err)
	}

	created, err := client.Post[map[string]string](t.Context(), c, "/create", map[string]string{"name": "x"})
	if err != nil || created["id"] != "2" {
		t.Fatalf("Post = %v, %v", created, err)
	}

	updated, err := client.Put[map[string]string](t.Context(), c, "/update", map[string]string{"name": "x"})
	if err != nil || updated["id"] != "2" {
		t.Fatalf("Put = %v, %v", updated, err)
	}

	if err := client.Delete(t.Context(), c, "/remove"); err != nil {
		t.Fatalf("Delete = %v", err)
	}
}
