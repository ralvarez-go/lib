package mcpserver_test

import (
	"fmt"

	"go.ralva.dev/lib/mcpserver"
)

func ExampleDefaultVersion() {
	fmt.Println(mcpserver.DefaultVersion)
	// Output: 0.1.0
}
