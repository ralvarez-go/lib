package outbox_test

import (
	"fmt"
	"time"

	"go.ralva.dev/lib/outbox"
)

func ExampleNewEvent() {
	_, err := outbox.NewEvent("loan.created", "loan-1", []byte(`{"amount":"100.00"}`), time.Now())
	fmt.Println(err)
	// Output: <nil>
}
