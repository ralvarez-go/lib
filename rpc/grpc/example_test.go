package grpc_test

import (
	"fmt"

	"go.ralva.dev/lib/errkind"
	libgrpc "go.ralva.dev/lib/rpc/grpc"
)

func ExampleKindCode() {
	// The transport renders the domain kind as a gRPC code; the handler only
	// names the kind, so every service answers a missing row the same way.
	fmt.Println(libgrpc.KindCode(errkind.KindNotFound))
	// Output: NotFound
}
