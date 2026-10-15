// Package connectrpckit builds ConnectRPC servers and clients with house
// defaults. It is the Connect counterpart of grpckit and ginkit: one HTTP
// handler serves the Connect, gRPC and gRPC-Web protocols from the same
// generated service, with panic recovery, structured request logging,
// request-id propagation, optional protobuf validation and one central
// domain-error mapping.
//
// The server is returned as a plain http.Handler assembled on an
// http.ServeMux; run it with svckit or net/http. This package never imports
// svckit and svckit never imports connect.
//
// Every interceptor is exported on its own so it can be mixed into a
// hand-built connect.HandlerOption list. Interceptors never put panic values,
// raw errors, request payloads or headers on the wire or in the logs.
package connectrpckit
