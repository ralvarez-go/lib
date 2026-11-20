package term_test

import (
	"fmt"

	"go.ralva.dev/lib/term"
)

func ExamplePadRight() {
	fmt.Printf("%q\n", term.PadRight("api", 6))
	// Output: "api   "
}
