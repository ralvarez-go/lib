package obs

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.30.0"
	"go.opentelemetry.io/otel/trace"
)

// InitTracer installs the process tracer provider and the W3C tracecontext
// propagator, and returns a tracer named after the service.
//
// An empty endpoint disables export: the provider is a no-op and the tracer is
// still safe to call. The returned shutdown must be deferred by main so the
// batcher flushes.
//
// It sets OTel's process-wide provider and propagator, which is how the OTel
// API reaches code that does not take a tracer explicitly. It keeps no global
// of its own: callers that need the tracer hold the returned value.
//
//nolint:ireturn // the vendor interface is the point
func InitTracer(
	ctx context.Context,
	serviceName, endpoint string,
) (trace.Tracer, func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagation.TraceContext{})

	var provider *sdktrace.TracerProvider
	if endpoint == "" {
		provider = sdktrace.NewTracerProvider()
	} else {
		res, err := resource.New(ctx,
			resource.WithAttributes(semconv.ServiceNameKey.String(serviceName)),
		)
		if err != nil {
			return nil, nil, fmt.Errorf("build otel resource: %w", err)
		}

		exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(endpoint))
		if err != nil {
			return nil, nil, fmt.Errorf("create otlp trace exporter: %w", err)
		}

		provider = sdktrace.NewTracerProvider(
			sdktrace.WithBatcher(exporter),
			sdktrace.WithResource(res),
		)
	}

	otel.SetTracerProvider(provider)

	return provider.Tracer(serviceName), provider.Shutdown, nil
}
