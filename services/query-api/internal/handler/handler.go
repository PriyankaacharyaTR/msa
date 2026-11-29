// Package handler implements the unified query and dashboard HTTP API.
package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"observability/query-api/internal/store"
)

// Handler holds service dependencies.
type Handler struct {
	client *store.Client
}

// New creates a Handler.
func New(c *store.Client) *Handler {
	return &Handler{client: c}
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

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
		"service":   "query-api",
		"status":    "ok",
		"timestamp": time.Now().UTC(),
	})
}

// GetServiceHealth handles GET /api/v1/services/health
// Returns health status of all sibling services.
func (h *Handler) GetServiceHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	health := h.client.GetServiceHealthSummary()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"services":  health,
		"timestamp": time.Now().UTC(),
	})
}

// GetLogs handles GET /api/v1/query/logs
// Proxies to log-processing service with time-range and filter support.
func (h *Handler) GetLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	p, err := parseQueryParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	q := r.URL.Query()
	resp, err := h.client.GetLogs(p, q.Get("level"), q.Get("search"), q.Get("trace_id"))
	if err != nil {
		writeError(w, http.StatusBadGateway, "log service error: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetMetrics handles GET /api/v1/query/metrics
// Proxies to metrics-aggregation service.
func (h *Handler) GetMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	p, err := parseQueryParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.client.GetMetricAggregations(p, r.URL.Query().Get("metric"))
	if err != nil {
		writeError(w, http.StatusBadGateway, "metrics service error: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetAnomalies handles GET /api/v1/query/anomalies
// Proxies to anomaly-detection service.
func (h *Handler) GetAnomalies(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	p, err := parseQueryParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	q := r.URL.Query()
	resp, err := h.client.GetAnomalies(p, q.Get("type"), q.Get("severity"))
	if err != nil {
		writeError(w, http.StatusBadGateway, "anomaly service error: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetAlerts handles GET /api/v1/query/alerts
// Proxies to anomaly-detection service.
func (h *Handler) GetAlerts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	p, err := parseQueryParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	q := r.URL.Query()
	resp, err := h.client.GetAlerts(p, q.Get("status"), q.Get("severity"))
	if err != nil {
		writeError(w, http.StatusBadGateway, "anomaly service error: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetDashboard handles GET /api/v1/dashboard
// Returns a combined health + recent anomalies + recent alerts snapshot.
func (h *Handler) GetDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	health := h.client.GetServiceHealthSummary()

	// Recent anomalies (last hour)
	from := time.Now().UTC().Add(-1 * time.Hour)
	p := store.QueryParams{From: from, Limit: 20}
	anomaliesResp, _ := h.client.GetAnomalies(p, "", "")
	alertsResp, _ := h.client.GetAlerts(p, "open", "")

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"service_health": health,
		"anomalies":      anomaliesResp,
		"open_alerts":    alertsResp,
		"timestamp":      time.Now().UTC(),
	})
}

// parseQueryParams extracts common query parameters from a request.
func parseQueryParams(r *http.Request) (store.QueryParams, error) {
	q := r.URL.Query()
	p := store.QueryParams{
		ServiceName: q.Get("service"),
	}
	var err error
	if fromStr := q.Get("from"); fromStr != "" {
		p.From, err = time.Parse(time.RFC3339, fromStr)
		if err != nil {
			return p, fmt.Errorf("invalid 'from' timestamp (use RFC3339)")
		}
	}
	if toStr := q.Get("to"); toStr != "" {
		p.To, err = time.Parse(time.RFC3339, toStr)
		if err != nil {
			return p, fmt.Errorf("invalid 'to' timestamp (use RFC3339)")
		}
	}
	if limitStr := q.Get("limit"); limitStr != "" {
		n, err := strconv.Atoi(limitStr)
		if err != nil || n <= 0 {
			return p, fmt.Errorf("limit must be a positive integer")
		}
		p.Limit = n
	}
	if offsetStr := q.Get("offset"); offsetStr != "" {
		n, err := strconv.Atoi(offsetStr)
		if err != nil || n < 0 {
			return p, fmt.Errorf("offset must be non-negative")
		}
		p.Offset = n
	}
	return p, nil
}
