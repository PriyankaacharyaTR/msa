// Package handler implements HTTP request handlers for the anomaly detection service.
package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"observability/anomaly-detection/internal/store"
)

// Handler holds service dependencies.
type Handler struct {
	store *store.Store
}

// New creates a Handler.
func New(s *store.Store) *Handler {
	return &Handler{store: s}
}

// ---- helpers -----------------------------------------------------------------

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]interface{}{
		"error": http.StatusText(code), "message": msg, "code": code,
	})
}

// ---- endpoints ---------------------------------------------------------------

// Health handles GET /health
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"service":   "anomaly-detection",
		"status":    "ok",
		"timestamp": time.Now().UTC(),
	})
}

// GetAnomalies handles GET /api/v1/anomalies
// Params: service, type, severity, from, to, resolved (bool), limit, offset
func (h *Handler) GetAnomalies(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	f := store.AnomalyFilter{
		ServiceName: q.Get("service"),
		Type:        q.Get("type"),
		Severity:    q.Get("severity"),
	}
	var err error
	if s := q.Get("from"); s != "" {
		if f.From, err = time.Parse(time.RFC3339, s); err != nil {
			writeError(w, http.StatusBadRequest, "invalid 'from' (use RFC3339)")
			return
		}
	}
	if s := q.Get("to"); s != "" {
		if f.To, err = time.Parse(time.RFC3339, s); err != nil {
			writeError(w, http.StatusBadRequest, "invalid 'to' (use RFC3339)")
			return
		}
	}
	if s := q.Get("resolved"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			writeError(w, http.StatusBadRequest, "resolved must be true or false")
			return
		}
		f.Resolved = &b
	}
	f.Limit, f.Offset = parsePage(q.Get("limit"), q.Get("offset"))

	data, total, err := h.store.QueryAnomalies(f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "query failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"data":   data,
		"total":  total,
		"limit":  f.Limit,
		"offset": f.Offset,
	})
}

// GetAlerts handles GET /api/v1/alerts
// Params: service, status, severity, from, to, limit, offset
func (h *Handler) GetAlerts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	f := store.AlertFilter{
		ServiceName: q.Get("service"),
		Status:      q.Get("status"),
		Severity:    q.Get("severity"),
	}
	var err error
	if s := q.Get("from"); s != "" {
		if f.From, err = time.Parse(time.RFC3339, s); err != nil {
			writeError(w, http.StatusBadRequest, "invalid 'from' (use RFC3339)")
			return
		}
	}
	if s := q.Get("to"); s != "" {
		if f.To, err = time.Parse(time.RFC3339, s); err != nil {
			writeError(w, http.StatusBadRequest, "invalid 'to' (use RFC3339)")
			return
		}
	}
	f.Limit, f.Offset = parsePage(q.Get("limit"), q.Get("offset"))

	data, total, err := h.store.QueryAlerts(f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "query failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"data":   data,
		"total":  total,
		"limit":  f.Limit,
		"offset": f.Offset,
	})
}

// UpdateAlertStatus handles PATCH /api/v1/alerts/{id}/status
func (h *Handler) UpdateAlertStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	idStr := extractPathSegment(r.URL.Path, 4)
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid alert id in path")
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	validStatuses := map[string]bool{"open": true, "acknowledged": true, "resolved": true}
	if !validStatuses[body.Status] {
		writeError(w, http.StatusUnprocessableEntity,
			fmt.Sprintf("status must be one of: open, acknowledged, resolved"))
		return
	}
	if err := h.store.UpdateAlertStatus(id, body.Status); err != nil {
		writeError(w, http.StatusInternalServerError, "update failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// GetStats handles GET /api/v1/stats
// Returns anomaly and alert summary counts.
func (h *Handler) GetStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	anomalyStats, err := h.store.AnomalyStats()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	alertStats, err := h.store.AlertSummary()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"anomalies_by_severity": anomalyStats,
		"alerts_by_status":      alertStats,
		"timestamp":             time.Now().UTC(),
	})
}

// GetThresholds handles GET /api/v1/thresholds
func (h *Handler) GetThresholds(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	data, err := h.store.ListThresholds(r.URL.Query().Get("service"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": data, "total": len(data)})
}

// UpsertThreshold handles POST /api/v1/thresholds
func (h *Handler) UpsertThreshold(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var t store.Threshold
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if t.ServiceName == "" || t.RuleType == "" {
		writeError(w, http.StatusUnprocessableEntity, "service_name and rule_type are required")
		return
	}
	if err := h.store.UpsertThreshold(&t); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

// ---- helpers -----------------------------------------------------------------

func parsePage(limitStr, offsetStr string) (limit, offset int) {
	limit = 100
	if limitStr != "" {
		if n, err := strconv.Atoi(limitStr); err == nil && n > 0 {
			limit = n
		}
	}
	if offsetStr != "" {
		if n, err := strconv.Atoi(offsetStr); err == nil && n >= 0 {
			offset = n
		}
	}
	return
}

func extractPathSegment(path string, n int) string {
	parts := []string{}
	start := 0
	for i := 0; i <= len(path); i++ {
		if i == len(path) || path[i] == '/' {
			if i > start {
				parts = append(parts, path[start:i])
			}
			start = i + 1
		}
	}
	if n < len(parts) {
		return parts[n]
	}
	return ""
}
