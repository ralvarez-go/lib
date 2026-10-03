package grpckit

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

// ErrorMapper turns a handler's domain error into the status the client sees.
// It runs innermost — after recovery, logging, validation and the
// ServerConfig interceptors — and only on a non-nil handler error, so it can
// map a typed domain error to a code and a client-safe message without caring
// about the layers above. Return nil to keep the original error.
//
// The mapper must never put internals on the wire: for an Internal/Unavailable
// code it should return a generic message (see [InternalMessage]) and log the
// real error itself.
type ErrorMapper func(ctx context.Context, err error) error

// MapErrorsUnary wraps the handler's error through mapper. A nil mapper is a
// pass-through, so a status error already built by the handler reaches the
// client unchanged.
func MapErrorsUnary(mapper ErrorMapper) grpc.UnaryServerInterceptor {
	if mapper == nil {
		return passThroughUnary
	}
	return func(
		ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler,
	) (any, error) {
		resp, err := handler(ctx, req)
		if err != nil {
			return nil, mapError(ctx, mapper, err)
		}
		return resp, nil
	}
}

// MapErrorsStream is [MapErrorsUnary]'s counterpart for streaming RPCs.
func MapErrorsStream(mapper ErrorMapper) grpc.StreamServerInterceptor {
	if mapper == nil {
		return passThroughStream
	}
	return func(
		srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler,
	) error {
		if err := handler(srv, ss); err != nil {
			return mapError(ss.Context(), mapper, err)
		}
		return nil
	}
}

// mapError applies mapper, keeping the original error when the mapper yields
// nil so a misbehaving mapper cannot turn a failure into a silent success.
func mapError(ctx context.Context, mapper ErrorMapper, err error) error {
	if mapped := mapper(ctx, err); mapped != nil {
		return mapped
	}
	return err
}

// passThroughUnary returns the handler's result unchanged.
func passThroughUnary(
	ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler,
) (any, error) {
	return handler(ctx, req)
}

// passThroughStream returns the handler's result unchanged.
func passThroughStream(
	srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler,
) error {
	return handler(srv, ss)
}

// StatusError returns the status error err carries, or nil when err is nil.
// It is the client-side companion of [ErrorMapper]: a client adapter uses it to
// surface the same code and message the server sent.
func StatusError(err error) error {
	if err == nil {
		return nil
	}
	return status.Convert(err).Err() //nolint:wrapcheck // re-normalizes to the same status
}
