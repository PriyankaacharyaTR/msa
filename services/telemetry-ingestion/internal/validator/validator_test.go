package validator_test

import (
	"testing"
	"time"

	"observability/telemetry-ingestion/internal/validator"
)

func TestValidateLog_Valid(t *testing.T) {
	r := &validator.IngestLogRequest{
		ServiceName: "user-service",
		Level:       "error",
		Message:     "something went wrong",
		Timestamp:   time.Now(),
	}
	if err := validator.ValidateLog(r); err != nil {
		t.Errorf("expected valid log, got error: %v", err)
	}
}

func TestValidateLog_MissingServiceName(t *testing.T) {
	r := &validator.IngestLogRequest{Level: "info", Message: "hi"}
	if err := validator.ValidateLog(r); err == nil {
		t.Error("expected error for missing service_name")
	}
}

func TestValidateLog_InvalidLevel(t *testing.T) {
	r := &validator.IngestLogRequest{
		ServiceName: "svc",
		Level:       "verbose", // not a valid level
		Message:     "hi",
	}
	if err := validator.ValidateLog(r); err == nil {
		t.Error("expected error for invalid level")
	}
}

func TestValidateLog_AllLevels(t *testing.T) {
	for _, lvl := range []string{"debug", "info", "warning", "error", "fatal"} {
		r := &validator.IngestLogRequest{ServiceName: "svc", Level: lvl, Message: "msg"}
		if err := validator.ValidateLog(r); err != nil {
			t.Errorf("level %q should be valid, got: %v", lvl, err)
		}
	}
}

func TestValidateLog_EmptyMessage(t *testing.T) {
	r := &validator.IngestLogRequest{ServiceName: "svc", Level: "info", Message: ""}
	if err := validator.ValidateLog(r); err == nil {
		t.Error("expected error for empty message")
	}
}

func TestValidateLog_DefaultTimestamp(t *testing.T) {
	r := &validator.IngestLogRequest{ServiceName: "svc", Level: "info", Message: "hi"}
	if err := validator.ValidateLog(r); err != nil {
		t.Fatal(err)
	}
	if r.Timestamp.IsZero() {
		t.Error("expected Timestamp to be set to now when zero")
	}
}

func TestValidateMetric_Valid(t *testing.T) {
	r := &validator.IngestMetricRequest{
		ServiceName: "svc",
		MetricName:  "response_time",
		Value:       142.5,
	}
	if err := validator.ValidateMetric(r); err != nil {
		t.Errorf("expected valid metric, got: %v", err)
	}
}

func TestValidateMetric_MissingMetricName(t *testing.T) {
	r := &validator.IngestMetricRequest{ServiceName: "svc", Value: 1.0}
	if err := validator.ValidateMetric(r); err == nil {
		t.Error("expected error for missing metric_name")
	}
}

func TestValidateTrace_Valid(t *testing.T) {
	now := time.Now()
	r := &validator.IngestTraceRequest{
		TraceID:       "trace-001",
		ServiceName:   "order-service",
		OperationName: "CreateOrder",
		StartTime:     now,
		EndTime:       now.Add(500 * time.Millisecond),
		Status:        "ok",
	}
	if err := validator.ValidateTrace(r); err != nil {
		t.Errorf("expected valid trace, got: %v", err)
	}
}

func TestValidateTrace_EndBeforeStart(t *testing.T) {
	now := time.Now()
	r := &validator.IngestTraceRequest{
		TraceID:       "t1",
		ServiceName:   "svc",
		OperationName: "op",
		StartTime:     now,
		EndTime:       now.Add(-1 * time.Second),
	}
	if err := validator.ValidateTrace(r); err == nil {
		t.Error("expected error when end_time before start_time")
	}
}

func TestValidateTrace_DefaultStatus(t *testing.T) {
	now := time.Now()
	r := &validator.IngestTraceRequest{
		TraceID:       "t1",
		ServiceName:   "svc",
		OperationName: "op",
		StartTime:     now,
		EndTime:       now.Add(100 * time.Millisecond),
	}
	if err := validator.ValidateTrace(r); err != nil {
		t.Fatal(err)
	}
	if r.Status != "ok" {
		t.Errorf("expected default status 'ok', got %q", r.Status)
	}
}
