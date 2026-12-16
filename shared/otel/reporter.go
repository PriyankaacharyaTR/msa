// reporter.go sends telemetry (logs, metrics, traces) to the platform's
// Telemetry Ingestion Service over HTTP, as a supplement to OTLP export.
// This path is used when the OTLP collector is unavailable or for direct
// RabbitMQ-backed log delivery.
package otel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// IngestURL returns the base URL of the telemetry ingestion service.
func IngestURL() string {
	return getEnv("TELEMETRY_INGESTION_URL", "http://localhost:8080")
}

// logPayload matches the validator.IngestLogRequest shape accepted by telemetry-ingestion.
type logPayload struct {
	ServiceName string            `json:"service_name"`
	Level       string            `json:"level"`
	Message     string            `json:"message"`
	Timestamp   time.Time         `json:"timestamp"`
	TraceID     string            `json:"trace_id,omitempty"`
	SpanID      string            `json:"span_id,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// metricPayload matches the validator.IngestMetricRequest shape.
type metricPayload struct {
	ServiceName string            `json:"service_name"`
	MetricName  string            `json:"metric_name"`
	Value       float64           `json:"value"`
	Unit        string            `json:"unit,omitempty"`
	Timestamp   time.Time         `json:"timestamp"`
	Labels      map[string]string `json:"labels,omitempty"`
}

// tracePayload matches the validator.IngestTraceRequest shape.
type tracePayload struct {
	TraceID       string    `json:"trace_id"`
	ServiceName   string    `json:"service_name"`
	OperationName string    `json:"operation_name"`
	StartTime     time.Time `json:"start_time"`
	EndTime       time.Time `json:"end_time"`
	Status        string    `json:"status"`
}

// Reporter sends structured telemetry to the ingestion service REST API.
type Reporter struct {
	serviceName  string
	ingestURL    string
	client       *http.Client
	meter        metric.Meter
	asyncQueue   chan func()
	done         chan struct{}
}

// NewReporter creates a Reporter for the given service.
// It starts background workers to handle fire-and-forget sends
// asynchronously, so bursts of simulated failures are delivered
// without a long serial drain.
func NewReporter(serviceName, ingestURL string) *Reporter {
	if ingestURL == "" {
		ingestURL = IngestURL()
	}
	r := &Reporter{
		serviceName: serviceName,
		ingestURL:   ingestURL,
		client:      &http.Client{Timeout: 5 * time.Second},
		meter:       otel.Meter(serviceName),
		asyncQueue:  make(chan func(), 4096),
		done:        make(chan struct{}),
	}
	for i := 0; i < 4; i++ {
		go r.worker()
	}
	return r
}

// Close drains the queue and shuts down the background worker.
func (r *Reporter) Close() {
	close(r.done)
}

func (r *Reporter) worker() {
	for {
		select {
		case fn, ok := <-r.asyncQueue:
			if !ok {
				return
			}
			fn()
		case <-r.done:
			// Drain remaining items
			for {
				select {
				case fn := <-r.asyncQueue:
					fn()
				default:
					return
				}
			}
		}
	}
}

// SendLog fires an asynchronous log delivery to the ingestion service.
func (r *Reporter) SendLog(ctx context.Context, level, message, traceID, spanID string, metadata map[string]string) {
	p := logPayload{
		ServiceName: r.serviceName,
		Level:       level,
		Message:     message,
		Timestamp:   time.Now().UTC(),
		TraceID:     traceID,
		SpanID:      spanID,
		Metadata:    metadata,
	}
	r.enqueue(func() {
		json.NewEncoder(os.Stdout).Encode(struct {
			logPayload
			Origin string `json:"telemetry_origin"`
		}{p, "reporter"})
		r.post(context.Background(), "/api/v1/telemetry/logs", p)
	})
}

// SendMetric fires an asynchronous metric delivery to the ingestion service.
func (r *Reporter) SendMetric(ctx context.Context, metricName string, value float64, unit string, labels map[string]string) {
	attributes := make([]attribute.KeyValue, 0, len(labels))
	for key, label := range labels {
		attributes = append(attributes, attribute.String(key, label))
	}
	if unit == "count" {
		if counter, err := r.meter.Float64Counter(metricName); err == nil {
			counter.Add(ctx, value, metric.WithAttributes(attributes...))
		}
	} else if histogram, err := r.meter.Float64Histogram(metricName, metric.WithUnit(unit)); err == nil {
		histogram.Record(ctx, value, metric.WithAttributes(attributes...))
	}

	p := metricPayload{
		ServiceName: r.serviceName,
		MetricName:  metricName,
		Value:       value,
		Unit:        unit,
		Timestamp:   time.Now().UTC(),
		Labels:      labels,
	}
	r.enqueue(func() { r.post(context.Background(), "/api/v1/telemetry/metrics", p) })
}

// SendTrace fires an asynchronous trace delivery to the ingestion service.
func (r *Reporter) SendTrace(ctx context.Context, traceID, operationName string, start, end time.Time, status string) {
	p := tracePayload{
		TraceID:       traceID,
		ServiceName:   r.serviceName,
		OperationName: operationName,
		StartTime:     start,
		EndTime:       end,
		Status:        status,
	}
	r.enqueue(func() { r.post(context.Background(), "/api/v1/telemetry/traces", p) })
}

func (r *Reporter) enqueue(fn func()) {
	select {
	case r.asyncQueue <- fn:
	default:
		// Queue full: log to stderr and drop to avoid blocking the caller.
		fmt.Fprintf(os.Stderr, "[reporter] telemetry queue full, dropping event\n")
	}
}

func (r *Reporter) post(ctx context.Context, path string, payload interface{}) {
	body, err := json.Marshal(payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[reporter] marshal error: %v\n", err)
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.ingestURL+path, bytes.NewReader(body))
	if err != nil {
		fmt.Fprintf(os.Stderr, "[reporter] build request error: %v\n", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[reporter] send error (%s): %v\n", path, err)
		return
	}
	resp.Body.Close()
}
