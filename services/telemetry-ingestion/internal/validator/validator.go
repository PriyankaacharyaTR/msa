// Package validator provides input validation for incoming telemetry payloads.
package validator

import (
	"fmt"
	"time"
)

// IngestLogRequest mirrors the shared model for local validation.
type IngestLogRequest struct {
	ServiceName string            `json:"service_name"`
	Level       string            `json:"level"`
	Message     string            `json:"message"`
	Timestamp   time.Time         `json:"timestamp"`
	TraceID     string            `json:"trace_id,omitempty"`
	SpanID      string            `json:"span_id,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// IngestMetricRequest mirrors the shared model for local validation.
type IngestMetricRequest struct {
	ServiceName string            `json:"service_name"`
	MetricName  string            `json:"metric_name"`
	Value       float64           `json:"value"`
	Unit        string            `json:"unit,omitempty"`
	Timestamp   time.Time         `json:"timestamp"`
	Labels      map[string]string `json:"labels,omitempty"`
}

// IngestTraceRequest mirrors the shared model for local validation.
type IngestTraceRequest struct {
	TraceID       string     `json:"trace_id"`
	ServiceName   string     `json:"service_name"`
	OperationName string     `json:"operation_name"`
	StartTime     time.Time  `json:"start_time"`
	EndTime       time.Time  `json:"end_time"`
	Status        string     `json:"status"`
	Spans         []SpanData `json:"spans,omitempty"`
}

// SpanData represents a single span for local validation.
type SpanData struct {
	SpanID        string            `json:"span_id"`
	ParentSpanID  string            `json:"parent_span_id,omitempty"`
	OperationName string            `json:"operation_name"`
	StartTime     time.Time         `json:"start_time"`
	EndTime       time.Time         `json:"end_time"`
	Status        string            `json:"status"`
	Tags          map[string]string `json:"tags,omitempty"`
}

var validLogLevels = map[string]bool{
	"debug": true, "info": true, "warning": true, "error": true, "fatal": true,
}

var validTraceStatuses = map[string]bool{
	"ok": true, "error": true,
}

// ValidateLog validates an incoming log request.
func ValidateLog(r *IngestLogRequest) error {
	if r.ServiceName == "" {
		return fmt.Errorf("service_name is required")
	}
	if len(r.ServiceName) > 128 {
		return fmt.Errorf("service_name must be 128 characters or fewer")
	}
	if r.Level == "" {
		return fmt.Errorf("level is required")
	}
	if !validLogLevels[r.Level] {
		return fmt.Errorf("level must be one of: debug, info, warning, error, fatal")
	}
	if r.Message == "" {
		return fmt.Errorf("message is required")
	}
	if len(r.Message) > 65535 {
		return fmt.Errorf("message must be 65535 characters or fewer")
	}
	if r.Timestamp.IsZero() {
		r.Timestamp = time.Now().UTC()
	}
	return nil
}

// ValidateMetric validates an incoming metric request.
func ValidateMetric(r *IngestMetricRequest) error {
	if r.ServiceName == "" {
		return fmt.Errorf("service_name is required")
	}
	if r.MetricName == "" {
		return fmt.Errorf("metric_name is required")
	}
	if len(r.MetricName) > 256 {
		return fmt.Errorf("metric_name must be 256 characters or fewer")
	}
	if r.Timestamp.IsZero() {
		r.Timestamp = time.Now().UTC()
	}
	return nil
}

// ValidateTrace validates an incoming trace request.
func ValidateTrace(r *IngestTraceRequest) error {
	if r.TraceID == "" {
		return fmt.Errorf("trace_id is required")
	}
	if r.ServiceName == "" {
		return fmt.Errorf("service_name is required")
	}
	if r.OperationName == "" {
		return fmt.Errorf("operation_name is required")
	}
	if r.StartTime.IsZero() {
		return fmt.Errorf("start_time is required")
	}
	if r.EndTime.IsZero() {
		return fmt.Errorf("end_time is required")
	}
	if r.EndTime.Before(r.StartTime) {
		return fmt.Errorf("end_time must not be before start_time")
	}
	if r.Status == "" {
		r.Status = "ok"
	}
	if !validTraceStatuses[r.Status] {
		return fmt.Errorf("status must be one of: ok, error")
	}
	for i, span := range r.Spans {
		if span.SpanID == "" {
			return fmt.Errorf("spans[%d].span_id is required", i)
		}
		if span.OperationName == "" {
			return fmt.Errorf("spans[%d].operation_name is required", i)
		}
		if span.EndTime.Before(span.StartTime) {
			return fmt.Errorf("spans[%d].end_time must not be before start_time", i)
		}
	}
	return nil
}
