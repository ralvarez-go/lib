package lifecycle_test

import (
	"fmt"

	"go.ralva.dev/lib/lifecycle"
)

func ExampleExitOK() {
	fmt.Println(lifecycle.ExitOK, lifecycle.ExitCode(nil), lifecycle.DefaultShutdownTimeout)
	// Output: 0 0 10s
}
