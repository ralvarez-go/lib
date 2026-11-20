package webpush_test

import (
	"fmt"

	"go.ralva.dev/lib/webpush"
)

func ExampleMaxPayloadSize() {
	// A push payload above the limit is rejected by the push service, so the
	// sender refuses it before the round trip.
	fmt.Println(webpush.MaxPayloadSize)
	// Output: 3993
}
