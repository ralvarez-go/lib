package connectrpc_test

import (
	"testing"

	"go.ralva.dev/lib/rpc/connectrpc"
)

func TestServerOptionsCompressMinBytes(t *testing.T) {
	t.Parallel()

	without := connectrpc.NewServer(connectrpc.ServerConfig{}).Options()
	with := connectrpc.NewServer(connectrpc.ServerConfig{
		CompressMinBytes: connectrpc.DefaultCompressMinBytes,
	}).Options()

	if connectrpc.DefaultCompressMinBytes != 1024 {
		t.Fatalf("DefaultCompressMinBytes = %d, want 1024", connectrpc.DefaultCompressMinBytes)
	}
	if len(with) != len(without)+1 {
		t.Fatalf("len(with) = %d, want %d (len(without)+1)", len(with), len(without)+1)
	}
}
