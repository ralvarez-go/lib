package nethttp_test

import (
	"fmt"

	"go.ralva.dev/lib/http/nethttp"
)

func ExampleValidRequestID() {
	fmt.Println(nethttp.ValidRequestID("0190fe3a-7c1b"), nethttp.ValidRequestID("not a request id"))
	// Output: true false
}
