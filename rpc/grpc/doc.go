// Package grpckit builds gRPC servers and clients with house defaults. It is
// the gRPC counterpart of ginkit: a server with panic recovery, structured
// request logging, optional protobuf validation and optional reflection, and
// a client that refuses to dial without an explicit transport choice.
//
// The returned *grpc.Server is run by svckit through its small GRPCServer
// interface; this package never imports svckit and svckit never imports grpc.
//
// Every interceptor is also exported on its own so it can be mixed into a
// hand-built grpc.NewServer call. Interceptors never put panic values, raw
// errors, request payloads or metadata on the wire or in the logs.
package grpckit
