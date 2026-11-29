// Package handler implements HTTP request handlers for the telemetry ingestion service.
package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"observability/telemetry-ingestion/internal/publisher"
	"observability/telemetry-ingestion/internal/validator"
)

// Handler holds dependencies for HTTP handlers.
type Handler struct {
	pub publisher.Sender
}

// New constructs a Handler with its dependencies.
func New(pub publisher.Sender) *Handler {
	return &Handler{pub: pub}
}

// writeJSON writes a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// writeError writes a standard JSON error response.
func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]interface{}{
		"error":   http.StatusText(code),
		"message": msg,
		"code":    code,
	})
}

// Health handles GET /health
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"service":   "telemetry-ingestion",
		"status":    "ok",
		"timestamp": time.Now().UTC(),
	})
}

// IngestLog handles POST /api/v1/telemetry/logs
func (h *Handler) IngestLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req validator.IngestLogRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	if err := validator.ValidateLog(&req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	if err := h.pub.PublishLog(r.Context(), req); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to publish log: "+err.Error())
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]string{
		"status":  "accepted",
		"message": "log event queued for processing",
	})
}

// IngestMetric handles POST /api/v1/telemetry/metrics
func (h *Handler) IngestMetric(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req validator.IngestMetricRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	if err := validator.ValidateMetric(&req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	if err := h.pub.PublishMetric(r.Context(), req); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to publish metric: "+err.Error())
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]string{
		"status":  "accepted",
		"message": "metric event queued for processing",
	})
}

// IngestTrace handles POST /api/v1/telemetry/traces
func (h *Handler) IngestTrace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req validator.IngestTraceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	if err := validator.ValidateTrace(&req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	if err := h.pub.PublishTrace(r.Context(), req); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to publish trace: "+err.Error())
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]string{
		"status":  "accepted",
		"message": "trace event queued for processing",
	})
}
