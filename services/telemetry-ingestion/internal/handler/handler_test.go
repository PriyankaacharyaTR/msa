// Package handler_test tests the HTTP handlers for the telemetry ingestion service
// using Go's standard httptest package — no external process required.
package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"observability/telemetry-ingestion/internal/handler"
	"observability/telemetry-ingestion/internal/publisher"
)

func buildServer(t *testing.T) *httptest.Server {
	t.Helper()
	pub, _ := publisher.NewNoop()
	h := handler.New(pub)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/api/v1/telemetry/logs", h.IngestLog)
	mux.HandleFunc("/api/v1/telemetry/metrics", h.IngestMetric)
	mux.HandleFunc("/api/v1/telemetry/traces", h.IngestTrace)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestHealth(t *testing.T) {
	srv := buildServer(t)

	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("health: got %d, want 200", resp.StatusCode)
	}
	var body map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&body)
	if body["status"] != "ok" {
		t.Errorf("health body status: got %v, want ok", body["status"])
	}
}

func TestIngestLog_Valid(t *testing.T) {
	srv := buildServer(t)

	payload := map[string]interface{}{
		"service_name": "test-svc",
		"level":        "info",
		"message":      "hello from test",
	}
	body, _ := json.Marshal(payload)
	resp, err := http.Post(srv.URL+"/api/v1/telemetry/logs",
		"application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Errorf("ingest log: got %d, want 202", resp.StatusCode)
	}
}

func TestIngestLog_AllLevels(t *testing.T) {
	srv := buildServer(t)
	for _, lvl := range []string{"debug", "info", "warning", "error", "fatal"} {
		payload := map[string]interface{}{
			"service_name": "svc",
			"level":        lvl,
			"message":      "msg",
		}
		body, _ := json.Marshal(payload)
		resp, _ := http.Post(srv.URL+"/api/v1/telemetry/logs",
			"application/json", bytes.NewReader(body))
		resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			t.Errorf("level %q: got %d, want 202", lvl, resp.StatusCode)
		}
	}
}

func TestIngestLog_InvalidLevel(t *testing.T) {
	srv := buildServer(t)

	payload := map[string]interface{}{
		"service_name": "svc",
		"level":        "verbose",
		"message":      "hi",
	}
	body, _ := json.Marshal(payload)
	resp, _ := http.Post(srv.URL+"/api/v1/telemetry/logs",
		"application/json", bytes.NewReader(body))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("invalid level: got %d, want 422", resp.StatusCode)
	}
}

func TestIngestLog_MissingServiceName(t *testing.T) {
	srv := buildServer(t)
	body, _ := json.Marshal(map[string]interface{}{
		"level": "info", "message": "hi",
	})
	resp, _ := http.Post(srv.URL+"/api/v1/telemetry/logs",
		"application/json", bytes.NewReader(body))
	resp.Body.Close()
	if resp.StatusCode == http.StatusAccepted {
		t.Error("missing service_name should not be accepted")
	}
}

func TestIngestMetric_Valid(t *testing.T) {
	srv := buildServer(t)

	payload := map[string]interface{}{
		"service_name": "api-gw",
		"metric_name":  "response_time",
		"value":        145.2,
		"unit":         "ms",
		"timestamp":    time.Now().UTC().Format(time.RFC3339),
	}
	body, _ := json.Marshal(payload)
	resp, _ := http.Post(srv.URL+"/api/v1/telemetry/metrics",
		"application/json", bytes.NewReader(body))
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Errorf("ingest metric: got %d, want 202", resp.StatusCode)
	}
}

func TestIngestMetric_MissingMetricName(t *testing.T) {
	srv := buildServer(t)
	body, _ := json.Marshal(map[string]interface{}{
		"service_name": "svc", "value": 1.0,
	})
	resp, _ := http.Post(srv.URL+"/api/v1/telemetry/metrics",
		"application/json", bytes.NewReader(body))
	resp.Body.Close()
	if resp.StatusCode == http.StatusAccepted {
		t.Error("missing metric_name should not be accepted")
	}
}

func TestIngestTrace_Valid(t *testing.T) {
	srv := buildServer(t)
	now := time.Now().UTC()
	payload := map[string]interface{}{
		"trace_id":       "trace-abc123",
		"service_name":   "order-service",
		"operation_name": "CreateOrder",
		"start_time":     now.Format(time.RFC3339),
		"end_time":       now.Add(300 * time.Millisecond).Format(time.RFC3339),
		"status":         "ok",
	}
	body, _ := json.Marshal(payload)
	resp, _ := http.Post(srv.URL+"/api/v1/telemetry/traces",
		"application/json", bytes.NewReader(body))
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Errorf("ingest trace: got %d, want 202", resp.StatusCode)
	}
}

func TestIngestTrace_EndBeforeStart(t *testing.T) {
	srv := buildServer(t)
	now := time.Now().UTC()
	payload := map[string]interface{}{
		"trace_id":       "t1",
		"service_name":   "svc",
		"operation_name": "op",
		"start_time":     now.Format(time.RFC3339),
		"end_time":       now.Add(-1 * time.Second).Format(time.RFC3339),
	}
	body, _ := json.Marshal(payload)
	resp, _ := http.Post(srv.URL+"/api/v1/telemetry/traces",
		"application/json", bytes.NewReader(body))
	resp.Body.Close()
	if resp.StatusCode == http.StatusAccepted {
		t.Error("end_time before start_time should not be accepted")
	}
}

func TestWrongMethod_ReturnsMethodNotAllowed(t *testing.T) {
	srv := buildServer(t)
	req, _ := http.NewRequest(http.MethodGet,
		srv.URL+"/api/v1/telemetry/logs", nil)
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET on POST endpoint: got %d, want 405", resp.StatusCode)
	}
}
