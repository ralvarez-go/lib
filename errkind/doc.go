// Package corekit is the transport-neutral error vocabulary shared by the
// house Go services: one [Kind] set and one [Error] shape that each transport
// maps once, through its own adapter.
//
// The vocabulary is stdlib-only and knows nothing about HTTP, gRPC or MCP. A
// domain classifies its failures into this shape with a [Classifier]
// (domain.ErrNotFound -> [KindNotFound]), and each transport renders the same
// typed error: [Kind.HTTPStatus] for a REST problem, a Kind -> codes.Code table
// in grpckit, [Kind.DefaultMessage] for an MCP tool error. [Kind.Retryable]
// marks the failures a read-only tool may retry.
//
// The neutral [Issue] is the shape gym.Issue, problem.FieldError and a
// protovalidate BadRequest all reduce to, so a validation failure is carried
// once and rendered per transport.
//
// The domain-agnostic conversions live in the corekit/xconv subpackage, the
// only one with a dependency.
package corekit
