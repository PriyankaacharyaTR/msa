// Package models defines shared data structures used across all microservices.
package models

import "time"

// LogLevel represents the severity level of a log entry.
type LogLevel string

const (
	LogLevelDebug   LogLevel = "debug"
	LogLevelInfo    LogLevel = "info"
	LogLevelWarning LogLevel = "warning"
	LogLevelError   LogLevel = "error"
	LogLevelFatal   LogLevel = "fatal"
)

// LogCategory classifies the type of log entry.
type LogCategory string

const (
	LogCategoryApplication LogCategory = "application"
	LogCategorySystem      LogCategory = "system"
	LogCategoryAccess      LogCategory = "access"
	LogCategorySecurity    LogCategory = "security"
)

// IngestLogRequest is the payload for ingesting a single log entry.
type IngestLogRequest struct {
	ServiceName string            `json:"service_name"`
	Level       LogLevel          `json:"level"`
	Message     string            `json:"message"`
	Timestamp   time.Time         `json:"timestamp"`
	TraceID     string            `json:"trace_id,omitempty"`
	SpanID      string            `json:"span_id,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// IngestMetricRequest is the payload for ingesting a metric data point.
type IngestMetricRequest struct {
	ServiceName string            `json:"service_name"`
	MetricName  string            `json:"metric_name"`
	Value       float64           `json:"value"`
	Unit        string            `json:"unit,omitempty"`
	Timestamp   time.Time         `json:"timestamp"`
	Labels      map[string]string `json:"labels,omitempty"`
}

// IngestTraceRequest is the payload for ingesting a distributed trace.
type IngestTraceRequest struct {
	TraceID     string     `json:"trace_id"`
	ServiceName string     `json:"service_name"`
	OperationName string   `json:"operation_name"`
	StartTime   time.Time  `json:"start_time"`
	EndTime     time.Time  `json:"end_time"`
	Status      string     `json:"status"` // "ok", "error"
	Spans       []SpanData `json:"spans,omitempty"`
}

// SpanData represents a single span within a trace.
type SpanData struct {
	SpanID        string            `json:"span_id"`
	ParentSpanID  string            `json:"parent_span_id,omitempty"`
	OperationName string            `json:"operation_name"`
	StartTime     time.Time         `json:"start_time"`
	EndTime       time.Time         `json:"end_time"`
	Status        string            `json:"status"`
	Tags          map[string]string `json:"tags,omitempty"`
}

// Log represents a stored, processed log entry.
type Log struct {
	ID          int64             `json:"id"`
	ServiceID   int64             `json:"service_id"`
	ServiceName string            `json:"service_name"`
	Level       LogLevel          `json:"level"`
	Category    LogCategory       `json:"category"`
	Message     string            `json:"message"`
	TraceID     string            `json:"trace_id,omitempty"`
	SpanID      string            `json:"span_id,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	Timestamp   time.Time         `json:"timestamp"`
	CreatedAt   time.Time         `json:"created_at"`
}

// Metric represents a stored metric data point.
type Metric struct {
	ID          int64             `json:"id"`
	ServiceID   int64             `json:"service_id"`
	ServiceName string            `json:"service_name"`
	MetricName  string            `json:"metric_name"`
	Value       float64           `json:"value"`
	Unit        string            `json:"unit,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
	Timestamp   time.Time         `json:"timestamp"`
	CreatedAt   time.Time         `json:"created_at"`
}

// AggregatedMetric holds computed statistical aggregations over a time window.
type AggregatedMetric struct {
	ID          int64     `json:"id"`
	ServiceName string    `json:"service_name"`
	MetricName  string    `json:"metric_name"`
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
	Count       int64     `json:"count"`
	Sum         float64   `json:"sum"`
	Min         float64   `json:"min"`
	Max         float64   `json:"max"`
	Avg         float64   `json:"avg"`
	P95         float64   `json:"p95"`
	P99         float64   `json:"p99"`
	CreatedAt   time.Time `json:"created_at"`
}

// Trace represents a stored distributed trace.
type Trace struct {
	ID            int64     `json:"id"`
	TraceID       string    `json:"trace_id"`
	ServiceID     int64     `json:"service_id"`
	ServiceName   string    `json:"service_name"`
	OperationName string    `json:"operation_name"`
	StartTime     time.Time `json:"start_time"`
	EndTime       time.Time `json:"end_time"`
	DurationMs    int64     `json:"duration_ms"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

// TraceSpan represents a stored span within a trace.
type TraceSpan struct {
	ID            int64             `json:"id"`
	TraceID       string            `json:"trace_id"`
	SpanID        string            `json:"span_id"`
	ParentSpanID  string            `json:"parent_span_id,omitempty"`
	ServiceName   string            `json:"service_name"`
	OperationName string            `json:"operation_name"`
	StartTime     time.Time         `json:"start_time"`
	EndTime       time.Time         `json:"end_time"`
	DurationMs    int64             `json:"duration_ms"`
	Status        string            `json:"status"`
	Tags          map[string]string `json:"tags,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
}

// Service represents a registered service.
type Service struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Version     string    `json:"version,omitempty"`
	Status      string    `json:"status"` // "healthy", "degraded", "down"
	LastSeenAt  time.Time `json:"last_seen_at"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Anomaly represents a detected anomaly event.
type Anomaly struct {
	ID          int64     `json:"id"`
	ServiceName string    `json:"service_name"`
	Type        string    `json:"type"` // "high_response_time", "error_rate", "threshold"
	Severity    string    `json:"severity"` // "low", "medium", "high", "critical"
	Description string    `json:"description"`
	MetricName  string    `json:"metric_name,omitempty"`
	Value       float64   `json:"value"`
	Threshold   float64   `json:"threshold"`
	DetectedAt  time.Time `json:"detected_at"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// Alert represents an alert triggered by an anomaly.
type Alert struct {
	ID          int64      `json:"id"`
	AnomalyID   int64      `json:"anomaly_id"`
	ServiceName string     `json:"service_name"`
	Title       string     `json:"title"`
	Message     string     `json:"message"`
	Severity    string     `json:"severity"`
	Status      string     `json:"status"` // "open", "acknowledged", "resolved"
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
}

// RabbitMQMessage wraps a telemetry payload for transport over RabbitMQ.
type RabbitMQMessage struct {
	Type      string      `json:"type"` // "log", "metric", "trace"
	Payload   interface{} `json:"payload"`
	Timestamp time.Time   `json:"timestamp"`
}

// HealthResponse is the standard health-check response.
type HealthResponse struct {
	Service   string            `json:"service"`
	Status    string            `json:"status"`
	Timestamp time.Time         `json:"timestamp"`
	Details   map[string]string `json:"details,omitempty"`
}

// ErrorResponse is the standard error response body.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}
