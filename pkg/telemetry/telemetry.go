// Package telemetry wires OpenTelemetry tracing for a service: an OTLP/gRPC
// exporter to the collector, a parent-based + ratio sampler, a service-identity
// Resource, and the W3C TraceContext + Baggage propagators.
//
// Metrics are exposed separately via Prometheus (see metrics.go) because the
// Prometheus pull model + client_golang is the de-facto K8s standard; traces go
// through the OTel collector which fans out to Jaeger/Tempo. This split is a
// deliberate, documented choice (docs/adr/0004-observability-stack.md).
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// Config controls trace export.
type Config struct {
	ServiceName    string
	ServiceVersion string
	Namespace      string
	Environment    string
	Endpoint       string  // host:port of the OTLP gRPC collector
	Insecure       bool    // disable TLS to the collector (dev only)
	SamplerRatio   float64 // 0..1; applied to root spans (parent decisions honoured)
	Enabled        bool    // when false, Init is a no-op returning a noop shutdown
}

// Init configures the global tracer provider and propagators. It returns a
// shutdown function that flushes pending spans; always defer it.
func Init(ctx context.Context, cfg Config) (shutdown func(context.Context) error, err error) {
	// Always install W3C propagation so context flows across HTTP/gRPC/Kafka,
	// even when local exporting is disabled.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	if !cfg.Enabled || cfg.Endpoint == "" {
		return func(context.Context) error { return nil }, nil
	}

	res, err := resource.New(
		ctx,
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			semconv.ServiceVersion(cfg.ServiceVersion),
			semconv.ServiceNamespace(cfg.Namespace),
			semconv.DeploymentEnvironment(cfg.Environment),
		),
		resource.WithHost(),
		resource.WithProcessRuntimeDescription(),
	)
	if err != nil {
		return nil, fmt.Errorf("build resource: %w", err)
	}

	opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(cfg.Endpoint)}
	if cfg.Insecure {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}
	exporter, err := otlptracegrpc.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("create otlp exporter: %w", err)
	}

	ratio := cfg.SamplerRatio
	if ratio <= 0 {
		ratio = 1.0
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(5*time.Second)),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
	)
	otel.SetTracerProvider(tp)

	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return errors.Join(tp.ForceFlush(ctx), tp.Shutdown(ctx))
	}, nil
}
