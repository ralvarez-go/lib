// Package lifecycle runs servers and long-lived services correctly.
//
// A listen or bind failure fails the process instead of being logged while
// the process idles, shutdown is graceful and uniform across net/http and
// gRPC servers, sibling services shut down together when one fails, and the
// process exit code says why it ended.
//
// The package depends on the standard library only. gRPC servers are
// supported through the small [GRPCServer] interface, which *grpc.Server
// satisfies without this package importing grpc.
package lifecycle
