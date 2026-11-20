package connectrpc_test

import (
	"fmt"

	"go.ralva.dev/lib/errkind"
	"go.ralva.dev/lib/rpc/connectrpc"
)

func ExampleKindCode() {
	fmt.Println(connectrpc.KindCode(errkind.KindNotFound))
	// Output: not_found
}
