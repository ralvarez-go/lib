package backoff_test

import (
	"fmt"
	"time"

	"go.ralva.dev/lib/resilience/backoff"
)

func ExampleNew() {
	b := backoff.New(backoff.Exponential{Initial: 100 * time.Millisecond, Max: 10 * time.Second})
	fmt.Println(b.Next() > 0, b.Next() > 0)
	// Output: true true
}
