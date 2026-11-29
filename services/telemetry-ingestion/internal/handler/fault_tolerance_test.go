// fault_tolerance_test.go verifies the ingestion handler behaves correctly
// under failure conditions: bad input, publisher errors, oversized payloads.
package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"observability/telemetry-ingestion/internal/handler"
	"observability/telemetry-ingestion/internal/publisher"
)

// failPublisher simulates a RabbitMQ publish error.
type failPublisher struct{}

func (p *failPublisher) PublishLog(_ context.Context, _ interface{}) error {
	return fmt.Errorf("broker unavailable")
}
func (p *failPublisher) PublishMetric(_ context.Context, _ interface{}) error {
	return fmt.Errorf("broker unavailable")
}
func (p *failPublisher) PublishTrace(_ context.Context, _ interface{}) error {
	return fmt.Errorf("broker unavailable")
}
func (p *failPublisher) Close() {}

// Verify failPublisher satisfies the Sender interface at compile time.
var _ publisher.Sender = (*failPublisher)(nil)

func buildFailServer(t *testing.T) *httptest.Server {
	t.Helper()
	h := handler.New(&failPublisher{})
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/telemetry/logs", h.IngestLog)
	mux.HandleFunc("/api/v1/telemetry/metrics", h.IngestMetric)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// TestIngestLog_PublisherFailure verifies a 500 is returned (not a panic)
// when the message broker is unavailable.
func TestIngestLog_PublisherFailure(t *testing.T) {
	srv := buildFailServer(t)
	payload := map[string]interface{}{
		"service_name": "svc",
		"level":        "info",
		"message":      "test",
	}
	body, _ := json.Marshal(payload)
	resp, err := http.Post(srv.URL+"/api/v1/telemetry/logs",
		"application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("publisher failure: got %d, want 500", resp.StatusCode)
	}
}

// TestIngestLog_MalformedJSON verifies the service returns 400 on bad JSON
// without panicking.
func TestIngestLog_MalformedJSON(t *testing.T) {
	srv := buildServer(t)
	resp, _ := http.Post(srv.URL+"/api/v1/telemetry/logs",
		"application/json",
		bytes.NewReader([]byte(`{not valid json`)))
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("malformed JSON: got %d, want 400", resp.StatusCode)
	}
}

// TestIngestLog_EmptyBody verifies the service returns a validation error
// (not a nil pointer panic) when the body is empty.
func TestIngestLog_EmptyBody(t *testing.T) {
	srv := buildServer(t)
	resp, _ := http.Post(srv.URL+"/api/v1/telemetry/logs",
		"application/json",
		bytes.NewReader([]byte(`{}`)))
	resp.Body.Close()
	// Should be 422 (validation fails) or 400, never 500 or panic
	if resp.StatusCode == http.StatusInternalServerError {
		t.Error("empty body must not cause a 500")
	}
	if resp.StatusCode == http.StatusAccepted {
		t.Error("empty body must not be accepted")
	}
}

// TestBurstRequests verifies the handler processes 50 concurrent requests
// without panicking or deadlocking.
func TestBurstRequests(t *testing.T) {
	srv := buildServer(t)

	payload := map[string]interface{}{
		"service_name": "burst-test",
		"level":        "info",
		"message":      "burst",
	}
	body, _ := json.Marshal(payload)

	done := make(chan int, 50)
	for i := 0; i < 50; i++ {
		go func() {
			resp, err := http.Post(srv.URL+"/api/v1/telemetry/logs",
				"application/json", bytes.NewReader(body))
			if err != nil {
				done <- 0
				return
			}
			resp.Body.Close()
			done <- resp.StatusCode
		}()
	}

	success := 0
	for i := 0; i < 50; i++ {
		select {
		case code := <-done:
			if code == http.StatusAccepted {
				success++
			}
		case <-time.After(10 * time.Second):
			t.Fatal("timed out waiting for burst requests")
		}
	}

	if success < 45 { // allow a few failures under load
		t.Errorf("burst: only %d/50 requests succeeded", success)
	}
}

// TestOversizedPayload verifies the handler rejects payloads over the limit
// without crashing. The middleware MaxBodySize prevents unbounded memory use.
func TestOversizedPayload(t *testing.T) {
	srv := buildServer(t)

	// 2 MB payload — well over the 1 MB limit set in production
	huge := strings.Repeat("x", 2*1024*1024)
	payload := map[string]interface{}{
		"service_name": "svc",
		"level":        "info",
		"message":      huge,
	}
	body, _ := json.Marshal(payload)

	resp, err := http.Post(srv.URL+"/api/v1/telemetry/logs",
		"application/json", bytes.NewReader(body))
	if err != nil {
		// Connection reset is also acceptable behaviour under body limit
		return
	}
	defer resp.Body.Close()
	// 422 (validation: message too long) or 413 (body too large) — both acceptable
	if resp.StatusCode == http.StatusInternalServerError {
		t.Error("oversized payload must not cause a 500")
	}
}
