package connectrpckit

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"
)

// InternalMessage is the message clients receive when a handler panics or
// fails unexpectedly. It never contains the panic value or the real error.
const InternalMessage = "an unexpected error occurred"

// ErrorMapper turns a handler's domain error into the error the client sees.
// It runs innermost — after recovery, logging, validation and the
// ServerConfig interceptors — and only on a non-nil handler error, so it can
// map a typed domain error to a code and a client-safe message without caring
// about the layers above. Return nil to keep the original error.
//
// The mapper must never put internals on the wire: for an Internal or
// Unavailable code it should return a generic message (see [InternalMessage])
// and log the real error itself.
type ErrorMapper func(ctx context.Context, err error) error

// MapErrors wraps handler errors through mapper for both unary and streaming
// handlers. A nil mapper is a pass-through, so an error the handler already
// built with connect.NewError reaches the client unchanged.
func MapErrors(mapper ErrorMapper) connect.Interceptor {
	if mapper == nil {
		return passThrough{}
	}

	return errorMapInterceptor{mapper: mapper}
}

// errorMapInterceptor applies an [ErrorMapper] to handler errors.
type errorMapInterceptor struct {
	mapper ErrorMapper
}

// WrapUnary maps the unary handler's error.
func (i errorMapInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		resp, err := next(ctx, req)
		if err != nil {
			return nil, mapError(ctx, i.mapper, err)
		}

		return resp, nil
	}
}

// WrapStreamingClient leaves the client side untouched.
func (i errorMapInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

// WrapStreamingHandler maps the streaming handler's error.
func (i errorMapInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if err := next(ctx, conn); err != nil {
			return mapError(ctx, i.mapper, err)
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

// KindErrorMapper returns an [ErrorMapper] that renders a corekit typed error
// through [KindConnectError], passes a *connect.Error through unchanged, and
// logs then answers CodeInternal with [InternalMessage] otherwise. A nil logger
// uses slog.Default(). Pass it as a ServerConfig's MapError.
func KindErrorMapper(logger *slog.Logger) ErrorMapper {
	logger = orDefault(logger)

	return func(ctx context.Context, err error) error {
		if err == nil {
			return nil
		}
		if mapped := KindConnectError(err); mapped != nil {
			return mapped
		}
		if _, ok := errors.AsType[*connect.Error](err); ok {
			return err
		}
		logger.ErrorContext(ctx, "connect handler error", "err", err)

		return connect.NewError(connect.CodeInternal, errors.New(InternalMessage))
	}
}

// ConnectError returns err as a *connect.Error, preserving the code and
// message a server sent, or nil when err is nil. It is the client-side
// companion of [ErrorMapper].
func ConnectError(err error) error {
	if err == nil {
		return nil
	}

	return connect.NewError(connect.CodeOf(err), err)
}

// passThrough is a no-op interceptor.
type passThrough struct{}

// WrapUnary returns next unchanged.
func (passThrough) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc { return next }

// WrapStreamingClient returns next unchanged.
func (passThrough) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

// WrapStreamingHandler returns next unchanged.
func (passThrough) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}
