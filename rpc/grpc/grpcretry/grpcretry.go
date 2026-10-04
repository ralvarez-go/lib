// Package grpcretry retries unary gRPC calls with the resilience module's
// retry policy. It lives in its own package so the root grpckit package keeps
// depending on grpc and protobuf only.
package grpcretry

import (
	"context"
	"errors"
	"slices"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ralvarezdev/resilience/retry"
)

// Config configures [UnaryClient].
type Config struct {
	// Idempotent reports whether a call to fullMethod ("/pkg.Service/Method")
	// is safe to repeat. Only those methods are ever retried. Nil retries
	// nothing: a retry can repeat a write the server already applied, so the
	// caller must opt methods in.
	Idempotent func(fullMethod string) bool

	// Codes are the status codes worth another attempt. Empty means
	// [codes.Unavailable] only.
	Codes []codes.Code

	// Policy is the retry policy. Its Retryable is ignored: Codes decides.
	// Zero values take the retry package defaults.
	Policy retry.Policy
}

// UnaryClient returns a client interceptor that retries idempotent unary calls
// that fail with one of cfg.Codes. The error it returns is the last gRPC
// error as the server sent it, not a *retry.Error, so status.FromError and
// codes keep working. Pass it as a grpc.WithChainUnaryInterceptor dial option.
func UnaryClient(cfg Config) grpc.UnaryClientInterceptor {
	retryable := cfg.Codes
	if len(retryable) == 0 {
		retryable = []codes.Code{codes.Unavailable}
	}
	policy := cfg.Policy
	policy.Retryable = func(err error) bool {
		return slices.Contains(retryable, status.Code(err))
	}

	return func(
		ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker, opts ...grpc.CallOption,
	) error {
		if cfg.Idempotent == nil || !cfg.Idempotent(method) {
			return invoker(ctx, method, req, reply, cc, opts...)
		}

		err := retry.DoErr(ctx, policy, func(ctx context.Context, _ int) error {
			return invoker(ctx, method, req, reply, cc, opts...)
		})
		if re, ok := errors.AsType[*retry.Error](err); ok {
			return re.Err
		}

		return err //nolint:wrapcheck // nil or the caller's own context error
	}
}
