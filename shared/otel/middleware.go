// middleware.go provides HTTP middleware that creates spans and injects
// trace context into outgoing requests.
package otel

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// middlewareReporters keeps one telemetry Reporter per instrumented service so
// request metrics can be delivered even when a handler creates none itself.
var middlewareReporters sync.Map // service name -> *Reporter

func reporterFor(serviceName string) *Reporter {
	any, _ := middlewareReporters.LoadOrStore(serviceName, NewReporter(serviceName, ""))
	return any.(*Reporter)
}


// responseWriter wraps http.ResponseWriter to capture the status code.
type responseWriter struct {
	http.ResponseWriter
	statusCode int
	written    int
}

func newResponseWriter(w http.ResponseWriter) *responseWriter {
	return &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	n, err := rw.ResponseWriter.Write(b)
	rw.written += n
	return n, err
}

// TraceMiddleware returns an http.Handler middleware that:
//   - Extracts incoming W3C TraceContext from request headers.
//   - Creates a server span for each request.
//   - Records HTTP method, route, status code, duration, and errors.
//   - Injects the span context into the request so handlers can derive child spans.
func TraceMiddleware(serviceName string, next http.Handler) http.Handler {
	tracer := otel.Tracer(serviceName)
	propagator := otel.GetTextMapPropagator()
	latency, _ := otel.Meter(serviceName).Float64Histogram("app.http.request.duration", metric.WithUnit("s"))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract upstream trace context (if any).
		ctx := propagator.Extract(r.Context(), propagation.HeaderCarrier(r.Header))

		spanName := fmt.Sprintf("%s %s", r.Method, r.URL.Path)
		ctx, span := tracer.Start(ctx, spanName,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				attribute.String("http.method", r.Method),
				attribute.String("http.url", r.URL.String()),
				attribute.String("http.scheme", "http"),
				attribute.String("service.name", serviceName),
			),
		)
		defer span.End()

		rw := newResponseWriter(w)
		start := time.Now()

		next.ServeHTTP(rw, r.WithContext(ctx))

		duration := time.Since(start)
		latency.Record(ctx, duration.Seconds(), metric.WithAttributes(
			attribute.String("http.method", r.Method),
			attribute.Int("http.status_code", rw.statusCode),
		))
		span.SetAttributes(
			attribute.Int("http.status_code", rw.statusCode),
			attribute.Int64("http.response_content_length", int64(rw.written)),
			attribute.Float64("http.duration_ms", float64(duration.Milliseconds())),
		)

		if rw.statusCode >= 500 {
			span.SetStatus(codes.Error, fmt.Sprintf("HTTP %d", rw.statusCode))
		} else {
			span.SetStatus(codes.Ok, "")
		}

		// Every request feeds the platform's aggregated metrics so error
		// rates, latency and traffic reflect live activity across services.
		rep := reporterFor(serviceName)
		labels := map[string]string{"service": serviceName}
		rep.SendMetric(ctx, "request_count", 1, "count", labels)
		rep.SendMetric(ctx, "response_time", float64(duration.Milliseconds()), "ms", labels)
		if rw.statusCode >= 500 {
			rep.SendMetric(ctx, "http.errors", 1, "count", labels)
		}
		if cpu, mem, ok := sampleUtilization(serviceName); ok {
			rep.SendMetric(ctx, "cpu_utilization", cpu, "percent", labels)
			rep.SendMetric(ctx, "memory_utilization", mem, "percent", labels)
		}
	})
}

// NewTracedClient returns an *http.Client whose Transport injects the current
// span's trace context into every outgoing request header.
func NewTracedClient() *http.Client {
	return &http.Client{
		Transport: &tracedTransport{base: http.DefaultTransport},
		Timeout:   10 * time.Second,
	}
}

type tracedTransport struct {
	base http.RoundTripper
}

func (t *tracedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	propagator := otel.GetTextMapPropagator()
	// Clone the request to avoid mutating the original.
	clone := req.Clone(req.Context())
	propagator.Inject(clone.Context(), propagation.HeaderCarrier(clone.Header))
	return t.base.RoundTrip(clone)
}
