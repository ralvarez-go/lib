package wails_test

import (
	"fmt"

	"go.ralva.dev/lib/wails"
)

func ExampleFetchShim() {
	shim := wails.FetchShim([]string{"/api"})
	fmt.Println(len(shim) > 0)
	// Output: true
}
