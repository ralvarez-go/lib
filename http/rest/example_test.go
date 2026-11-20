package rest_test

import (
	"fmt"

	"go.ralva.dev/lib/http/rest"
)

func ExampleEncodeCursor() {
	// The cursor is opaque to the client: it carries the sort value and the id
	// of the last row, so the next page can resume after it.
	token := rest.EncodeCursor("2026-11-20T00:00:00Z", "9f3c")

	sortValue, id, err := rest.DecodeCursor(token)
	fmt.Println(sortValue, id, err)
	// Output: 2026-11-20T00:00:00Z 9f3c <nil>
}
