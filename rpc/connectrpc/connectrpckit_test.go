package connectrpckit_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"connectrpc.com/grpchealth"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/stretchr/testify/require"

	"github.com/ralvarezdev/corekit"

	"github.com/ralvarezdev/connectrpckit"
)

// discardLogger returns a logger that drops every record.
func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

// detailReasons collects the ErrorInfo reasons carried by a connect error.
func detailReasons(t *testing.T, err *connect.Error) []string {
	t.Helper()

	reasons := make([]string, 0, len(err.Details()))
	for _, detail := range err.Details() {
		msg, detailErr := detail.Value()
		require.NoError(t, detailErr)
		if info, ok := msg.(*errdetails.ErrorInfo); ok {
			reasons = append(reasons, info.GetReason())
		}
	}

	return reasons
}

func TestKindConnectError(t *testing.T) {
	t.Parallel()

	typed := &corekit.Error{ //nolint:exhaustruct // only the fields under test are set
		Kind: corekit.KindNotFound,
		Err:  errors.New("pool missing"),
	}
	got := connectrpckit.KindConnectError(typed)
	require.NotNil(t, got)
	require.Equal(t, connect.CodeNotFound, got.Code())
	require.Contains(t, detailReasons(t, got), "not_found")
}

func TestKindConnectError_UnknownIsNil(t *testing.T) {
	t.Parallel()

	require.Nil(t, connectrpckit.KindConnectError(errors.New("plain")))
	require.Nil(t, connectrpckit.KindConnectError(&corekit.Error{ //nolint:exhaustruct // zero kind is the point
		Err: errors.New("unclassified"),
	}))
}

func TestKindErrorMapper(t *testing.T) {
	t.Parallel()

	mapper := connectrpckit.KindErrorMapper(discardLogger())

	mapped := mapper(t.Context(), &corekit.Error{ //nolint:exhaustruct // only kind matters
		Kind: corekit.KindConflict,
		Err:  errors.New("duplicate"),
	})
	require.Equal(t, connect.CodeAlreadyExists, connect.CodeOf(mapped))

	internal := mapper(t.Context(), errors.New("boom"))
	require.Equal(t, connect.CodeInternal, connect.CodeOf(internal))
	mappedInternal, ok := errors.AsType[*connect.Error](internal)
	require.True(t, ok)
	require.Equal(t, connectrpckit.InternalMessage, mappedInternal.Message())

	already := connect.NewError(connect.CodeFailedPrecondition, errors.New("stale"))
	require.ErrorIs(t, mapper(t.Context(), already), already)
}

func TestRecovery(t *testing.T) {
	t.Parallel()

	server := connectrpckit.NewServer(
		connectrpckit.ServerConfig{Logger: discardLogger()},
	) //nolint:exhaustruct // defaults are the point
	procedure := "/test.v1.PanicService/Boom"
	handler := connect.NewUnaryHandler(
		procedure,
		func(context.Context, *connect.Request[wrapperspb.StringValue]) (*connect.Response[wrapperspb.StringValue], error) {
			panic("kaboom")
		},
		server.Options()...,
	)
	mux := http.NewServeMux()
	mux.Handle(procedure, handler)
	testServer := httptest.NewServer(mux)
	t.Cleanup(testServer.Close)

	client := connectrpckit.NewClient[wrapperspb.StringValue, wrapperspb.StringValue](
		testServer.URL+procedure, connectrpckit.ClientConfig{}, //nolint:exhaustruct // defaults are the point
	)
	_, err := client.CallUnary(t.Context(), connect.NewRequest(wrapperspb.String("hi")))
	require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
}

func TestRequestIDRoundTrip(t *testing.T) {
	t.Parallel()

	server := connectrpckit.NewServer(connectrpckit.ServerConfig{ //nolint:exhaustruct // defaults plus request id
		Logger:    discardLogger(),
		RequestID: true,
	})
	procedure := "/test.v1.EchoService/Echo"
	handler := connect.NewUnaryHandler(
		procedure,
		func(ctx context.Context, req *connect.Request[wrapperspb.StringValue]) (*connect.Response[wrapperspb.StringValue], error) {
			got := connectrpckit.RequestIDFromContext(ctx)
			require.NotEmpty(t, got)

			return connect.NewResponse(wrapperspb.String(req.Msg.GetValue() + "|" + got)), nil
		},
		server.Options()...,
	)
	mux := http.NewServeMux()
	mux.Handle(procedure, handler)
	testServer := httptest.NewServer(mux)
	t.Cleanup(testServer.Close)

	client := connectrpckit.NewClient[wrapperspb.StringValue, wrapperspb.StringValue](
		testServer.URL+procedure,
		connectrpckit.ClientConfig{RequestID: true}, //nolint:exhaustruct // defaults plus request id
	)
	ctx := connectrpckit.WithRequestID(t.Context(), "req-123")
	resp, err := client.CallUnary(ctx, connect.NewRequest(wrapperspb.String("hi")))
	require.NoError(t, err)
	require.Equal(t, "hi|req-123", resp.Msg.GetValue())
}

func TestRequestIDMintsWhenAbsent(t *testing.T) {
	t.Parallel()

	server := connectrpckit.NewServer(connectrpckit.ServerConfig{ //nolint:exhaustruct // defaults plus request id
		Logger:    discardLogger(),
		RequestID: true,
	})
	procedure := "/test.v1.EchoService/Echo"
	handler := connect.NewUnaryHandler(
		procedure,
		func(ctx context.Context, _ *connect.Request[wrapperspb.StringValue]) (*connect.Response[wrapperspb.StringValue], error) {
			return connect.NewResponse(wrapperspb.String(connectrpckit.RequestIDFromContext(ctx))), nil
		},
		server.Options()...,
	)
	mux := http.NewServeMux()
	mux.Handle(procedure, handler)
	testServer := httptest.NewServer(mux)
	t.Cleanup(testServer.Close)

	client := connectrpckit.NewClient[wrapperspb.StringValue, wrapperspb.StringValue](
		testServer.URL+procedure, connectrpckit.ClientConfig{}, //nolint:exhaustruct // defaults are the point
	)
	resp, err := client.CallUnary(t.Context(), connect.NewRequest(wrapperspb.String("hi")))
	require.NoError(t, err)
	require.NotEmpty(t, resp.Msg.GetValue())
}

func TestHealthHandle(t *testing.T) {
	t.Parallel()

	handle := connectrpckit.NewHealthHandle("test.v1.EchoService")
	server := connectrpckit.NewServer(
		connectrpckit.ServerConfig{Logger: discardLogger()},
	) //nolint:exhaustruct // defaults are the point
	mux := server.NewServeMux(handle.Register)
	testServer := httptest.NewServer(mux)
	t.Cleanup(testServer.Close)

	client := grpchealth.NewClient(testServer.Client(), testServer.URL)
	resp, err := client.Check(
		t.Context(),
		&grpchealth.CheckRequest{Service: "test.v1.EchoService"},
	) //nolint:exhaustruct // only service matters
	require.NoError(t, err)
	require.Equal(t, grpchealth.StatusServing, resp.Status)

	handle.SetServing("test.v1.EchoService", false)
	resp, err = client.Check(
		t.Context(),
		&grpchealth.CheckRequest{Service: "test.v1.EchoService"},
	) //nolint:exhaustruct // only service matters
	require.NoError(t, err)
	require.Equal(t, grpchealth.StatusNotServing, resp.Status)
}

func TestBearerToken(t *testing.T) {
	t.Parallel()

	header := http.Header{}
	require.Empty(t, connectrpckit.BearerToken(header))

	header.Set(connectrpckit.AuthorizationHeader, "Bearer fpat_abc")
	require.Equal(t, "fpat_abc", connectrpckit.BearerToken(header))

	header.Set(connectrpckit.AuthorizationHeader, "Basic abc")
	require.Empty(t, connectrpckit.BearerToken(header))
}

func TestKindCode(t *testing.T) {
	t.Parallel()

	cases := map[corekit.Kind]connect.Code{
		corekit.KindNotFound:        connect.CodeNotFound,
		corekit.KindInvalid:         connect.CodeInvalidArgument,
		corekit.KindConflict:        connect.CodeAlreadyExists,
		corekit.KindForbidden:       connect.CodePermissionDenied,
		corekit.KindUnauthenticated: connect.CodeUnauthenticated,
		corekit.KindUnavailable:     connect.CodeUnavailable,
		corekit.KindPrecondition:    connect.CodeFailedPrecondition,
		corekit.KindUnknown:         connect.CodeInternal,
	}
	for kind, want := range cases {
		require.Equal(t, want, connectrpckit.KindCode(kind), "kind %d", kind)
	}
}
