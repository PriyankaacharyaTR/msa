// Package otel provides OpenTelemetry SDK initialisation helpers shared across
// all sample application microservices.
//
// It configures:
//   - A TracerProvider that exports spans via OTLP/HTTP.
//   - A MeterProvider that exports metrics via OTLP/HTTP.
//   - W3C TraceContext + Baggage propagation (and optional B3).
//
// The OTLP endpoint is typically an OpenTelemetry Collector, which then
// forwards telemetry to the platform's ingestion service or directly to
// RabbitMQ via the collector pipeline.
package otel

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/propagation"
)

// Provider bundles TracerProvider and MeterProvider with a combined Shutdown.
type Provider struct {
	TracerProvider *sdktrace.TracerProvider
	MeterProvider  *sdkmetric.MeterProvider
	Tracer         trace.Tracer
	Meter          metric.Meter
}

// Config holds OpenTelemetry configuration.
type Config struct {
	ServiceName    string
	ServiceVersion string
	Environment    string
	OTLPEndpoint   string // e.g. "otel-collector:4318" (no scheme, otlptracehttp adds http://)
}

// LoadConfig reads OTel config from environment variables with sensible defaults.
func LoadConfig(serviceName string) Config {
	return Config{
		ServiceName:    serviceName,
		ServiceVersion: getEnv("SERVICE_VERSION", "1.0.0"),
		Environment:    getEnv("ENVIRONMENT", "development"),
		OTLPEndpoint:   getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4318"),
	}
}

// New initialises both providers and registers them as global OTel providers.
// Call Shutdown on the returned Provider during graceful shutdown.
func New(ctx context.Context, cfg Config) (*Provider, error) {
	res, err := buildResource(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("build otel resource: %w", err)
	}

	tp, err := buildTracerProvider(ctx, res, cfg.OTLPEndpoint)
	if err != nil {
		return nil, fmt.Errorf("build tracer provider: %w", err)
	}

	mp, err := buildMeterProvider(ctx, res, cfg.OTLPEndpoint)
	if err != nil {
		tp.Shutdown(ctx)
		return nil, fmt.Errorf("build meter provider: %w", err)
	}

	// Register as global providers so instrumentation libraries pick them up.
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)

	// W3C TraceContext + Baggage propagation (interoperable with OTEL ecosystem).
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	tracer := tp.Tracer(cfg.ServiceName, trace.WithInstrumentationVersion(cfg.ServiceVersion))
	meter := mp.Meter(cfg.ServiceName, metric.WithInstrumentationVersion(cfg.ServiceVersion))

	return &Provider{
		TracerProvider: tp,
		MeterProvider:  mp,
		Tracer:         tracer,
		Meter:          meter,
	}, nil
}

// Shutdown flushes and closes both providers. Call during graceful shutdown.
func (p *Provider) Shutdown(ctx context.Context) {
	if p.TracerProvider != nil {
		p.TracerProvider.Shutdown(ctx)
	}
	if p.MeterProvider != nil {
		p.MeterProvider.Shutdown(ctx)
	}
}

// buildResource constructs an OTel Resource describing this service.
//
// Only stable service-identity attributes are included. The collector's
// prometheus exporter converts every resource attribute into a metric label,
// so process/OS attributes (pid, command path, descriptors, ...) would blow
// up Prometheus label cardinality on every restart and slow its queries.
func buildResource(ctx context.Context, cfg Config) (*resource.Resource, error) {
	return resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			semconv.ServiceVersion(cfg.ServiceVersion),
			attribute.String("deployment.environment", cfg.Environment),
		),
	)
}

// buildTracerProvider creates an OTLP/HTTP span exporter and wraps it in a
// BatchSpanProcessor for efficient, non-blocking export.
func buildTracerProvider(ctx context.Context, res *resource.Resource, endpoint string) (*sdktrace.TracerProvider, error) {
	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpoint(endpoint),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithTimeout(10*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("create trace exporter: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter,
			sdktrace.WithBatchTimeout(5*time.Second),
			sdktrace.WithMaxExportBatchSize(512),
		),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)
	return tp, nil
}

// buildMeterProvider creates an OTLP/HTTP metric exporter with a 15-second
// periodic reader.
func buildMeterProvider(ctx context.Context, res *resource.Resource, endpoint string) (*sdkmetric.MeterProvider, error) {
	exporter, err := otlpmetrichttp.New(ctx,
		otlpmetrichttp.WithEndpoint(endpoint),
		otlpmetrichttp.WithInsecure(),
		otlpmetrichttp.WithTimeout(10*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("create metric exporter: %w", err)
	}

	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter,
			sdkmetric.WithInterval(15*time.Second),
		)),
		sdkmetric.WithResource(res),
	)
	return mp, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
