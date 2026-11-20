package conv_test

import (
	"fmt"

	"go.ralva.dev/lib/conv"
)

func ExampleDeref() {
	port := 8080

	fmt.Println(conv.Deref(&port, 0), conv.Deref[int](nil, 5432))
	// Output: 8080 5432
}
