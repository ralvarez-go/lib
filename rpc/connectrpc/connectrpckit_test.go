package connectrpc_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"connectrpc.com/grpchealth"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/stretchr/testify/require"

	"go.ralva.dev/lib/errkind"

	"go.ralva.dev/lib/rpc/connectrpc"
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

	typed := &errkind.Error{ //nolint:exhaustruct // only the fields under test are set
		Kind: errkind.KindNotFound,
		Err:  errors.New("pool missing"),
	}
	got := connectrpc.KindConnectError(typed)
	require.NotNil(t, got)
	require.Equal(t, connect.CodeNotFound, got.Code())
	require.Contains(t, detailReasons(t, got), "not_found")
}

func TestKindConnectError_UnknownIsNil(t *testing.T) {
	t.Parallel()

	require.Nil(t, connectrpc.KindConnectError(errors.New("plain")))
	require.Nil(t, connectrpc.KindConnectError(&errkind.Error{ //nolint:exhaustruct // zero kind is the point
		Err: errors.New("unclassified"),
	}))
}

func TestKindErrorMapper(t *testing.T) {
	t.Parallel()

	mapper := connectrpc.KindErrorMapper(discardLogger())

	mapped := mapper(t.Context(), &errkind.Error{ //nolint:exhaustruct // only kind matters
		Kind: errkind.KindConflict,
		Err:  errors.New("duplicate"),
	})
	require.Equal(t, connect.CodeAlreadyExists, connect.CodeOf(mapped))

	internal := mapper(t.Context(), errors.New("boom"))
	require.Equal(t, connect.CodeInternal, connect.CodeOf(internal))
	mappedInternal, ok := errors.AsType[*connect.Error](internal)
	require.True(t, ok)
	require.Equal(t, connectrpc.InternalMessage, mappedInternal.Message())

	already := connect.NewError(connect.CodeFailedPrecondition, errors.New("stale"))
	require.ErrorIs(t, mapper(t.Context(), already), already)
}

func TestRecovery(t *testing.T) {
	t.Parallel()

	server := connectrpc.NewServer(
		connectrpc.ServerConfig{Logger: discardLogger()},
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

	client := connectrpc.NewClient[wrapperspb.StringValue, wrapperspb.StringValue](
		testServer.URL+procedure, connectrpc.ClientConfig{}, //nolint:exhaustruct // defaults are the point
	)
	_, err := client.CallUnary(t.Context(), connect.NewRequest(wrapperspb.String("hi")))
	require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
}

func TestRequestIDRoundTrip(t *testing.T) {
	t.Parallel()

	server := connectrpc.NewServer(connectrpc.ServerConfig{ //nolint:exhaustruct // defaults plus request id
		Logger:    discardLogger(),
		RequestID: true,
	})
	procedure := "/test.v1.EchoService/Echo"
	handler := connect.NewUnaryHandler(
		procedure,
		func(ctx context.Context, req *connect.Request[wrapperspb.StringValue]) (*connect.Response[wrapperspb.StringValue], error) {
			got := connectrpc.RequestIDFromContext(ctx)
			require.NotEmpty(t, got)

			return connect.NewResponse(wrapperspb.String(req.Msg.GetValue() + "|" + got)), nil
		},
		server.Options()...,
	)
	mux := http.NewServeMux()
	mux.Handle(procedure, handler)
	testServer := httptest.NewServer(mux)
	t.Cleanup(testServer.Close)

	client := connectrpc.NewClient[wrapperspb.StringValue, wrapperspb.StringValue](
		testServer.URL+procedure,
		connectrpc.ClientConfig{RequestID: true}, //nolint:exhaustruct // defaults plus request id
	)
	ctx := connectrpc.WithRequestID(t.Context(), "req-123")
	resp, err := client.CallUnary(ctx, connect.NewRequest(wrapperspb.String("hi")))
	require.NoError(t, err)
	require.Equal(t, "hi|req-123", resp.Msg.GetValue())
}

func TestRequestIDLoggedBeforeLoggingInterceptor(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	server := connectrpc.NewServer(connectrpc.ServerConfig{ //nolint:exhaustruct // defaults plus request id
		Logger:    logger,
		RequestID: true,
	})
	procedure := "/test.v1.EchoService/LogReqID"
	handler := connect.NewUnaryHandler(
		procedure,
		func(_ context.Context, req *connect.Request[wrapperspb.StringValue]) (*connect.Response[wrapperspb.StringValue], error) {
			return connect.NewResponse(req.Msg), nil
		},
		server.Options()...,
	)
	mux := http.NewServeMux()
	mux.Handle(procedure, handler)
	testServer := httptest.NewServer(mux)
	t.Cleanup(testServer.Close)

	client := connectrpc.NewClient[wrapperspb.StringValue, wrapperspb.StringValue](
		testServer.URL+procedure,
		connectrpc.ClientConfig{RequestID: true}, //nolint:exhaustruct // defaults plus request id
	)
	ctx := connectrpc.WithRequestID(t.Context(), "req-log-42")
	_, err := client.CallUnary(ctx, connect.NewRequest(wrapperspb.String("hi")))
	require.NoError(t, err)
	require.Contains(t, buf.String(), `"request_id":"req-log-42"`)
}

func TestDefaultReadMaxBytesRejectsOversizedMessage(t *testing.T) {
	t.Parallel()

	server := connectrpc.NewServer(connectrpc.ServerConfig{Logger: discardLogger()}) //nolint:exhaustruct // defaults
	procedure := "/test.v1.EchoService/Big"
	handler := connect.NewUnaryHandler(
		procedure,
		func(_ context.Context, req *connect.Request[wrapperspb.StringValue]) (*connect.Response[wrapperspb.StringValue], error) {
			return connect.NewResponse(req.Msg), nil
		},
		server.Options()...,
	)
	mux := http.NewServeMux()
	mux.Handle(procedure, handler)
	testServer := httptest.NewServer(mux)
	t.Cleanup(testServer.Close)

	client := connectrpc.NewClient[wrapperspb.StringValue, wrapperspb.StringValue](
		testServer.URL+procedure, connectrpc.ClientConfig{}, //nolint:exhaustruct // defaults
	)
	big := strings.Repeat("a", connectrpc.DefaultReadMaxBytes+1024)
	_, err := client.CallUnary(t.Context(), connect.NewRequest(wrapperspb.String(big)))
	require.Equal(t, connect.CodeResourceExhausted, connect.CodeOf(err))
}

func TestRequestIDMintsWhenAbsent(t *testing.T) {
	t.Parallel()

	server := connectrpc.NewServer(connectrpc.ServerConfig{ //nolint:exhaustruct // defaults plus request id
		Logger:    discardLogger(),
		RequestID: true,
	})
	procedure := "/test.v1.EchoService/Echo"
	handler := connect.NewUnaryHandler(
		procedure,
		func(ctx context.Context, _ *connect.Request[wrapperspb.StringValue]) (*connect.Response[wrapperspb.StringValue], error) {
			return connect.NewResponse(wrapperspb.String(connectrpc.RequestIDFromContext(ctx))), nil
		},
		server.Options()...,
	)
	mux := http.NewServeMux()
	mux.Handle(procedure, handler)
	testServer := httptest.NewServer(mux)
	t.Cleanup(testServer.Close)

	client := connectrpc.NewClient[wrapperspb.StringValue, wrapperspb.StringValue](
		testServer.URL+procedure, connectrpc.ClientConfig{}, //nolint:exhaustruct // defaults are the point
	)
	resp, err := client.CallUnary(t.Context(), connect.NewRequest(wrapperspb.String("hi")))
	require.NoError(t, err)
	require.NotEmpty(t, resp.Msg.GetValue())
}

func TestHealthHandle(t *testing.T) {
	t.Parallel()

	handle := connectrpc.NewHealthHandle("test.v1.EchoService")
	server := connectrpc.NewServer(
		connectrpc.ServerConfig{Logger: discardLogger()},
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
	require.Empty(t, connectrpc.BearerToken(header))

	header.Set(connectrpc.AuthorizationHeader, "Bearer fpat_abc")
	require.Equal(t, "fpat_abc", connectrpc.BearerToken(header))

	header.Set(connectrpc.AuthorizationHeader, "Basic abc")
	require.Empty(t, connectrpc.BearerToken(header))
}

func TestKindCode(t *testing.T) {
	t.Parallel()

	cases := map[errkind.Kind]connect.Code{
		errkind.KindNotFound:        connect.CodeNotFound,
		errkind.KindInvalid:         connect.CodeInvalidArgument,
		errkind.KindConflict:        connect.CodeAlreadyExists,
		errkind.KindForbidden:       connect.CodePermissionDenied,
		errkind.KindUnauthenticated: connect.CodeUnauthenticated,
		errkind.KindUnavailable:     connect.CodeUnavailable,
		errkind.KindPrecondition:    connect.CodeFailedPrecondition,
		errkind.KindUnknown:         connect.CodeInternal,
	}
	for kind, want := range cases {
		require.Equal(t, want, connectrpc.KindCode(kind), "kind %d", kind)
	}
}
