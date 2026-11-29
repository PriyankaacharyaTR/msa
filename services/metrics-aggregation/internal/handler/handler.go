// Package handler implements HTTP request handlers for the metrics aggregation service.
package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"observability/metrics-aggregation/internal/store"
)

// Handler holds service dependencies.
type Handler struct {
	store *store.Store
}

// New creates a Handler.
func New(s *store.Store) *Handler {
	return &Handler{store: s}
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
		"service":   "metrics-aggregation",
		"status":    "ok",
		"timestamp": time.Now().UTC(),
	})
}

// GetAggregations handles GET /api/v1/metrics/aggregations
// Query params: service, metric, from, to, limit, offset
func (h *Handler) GetAggregations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	f, err := parseFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	data, total, err := h.store.QueryAggregations(f)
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

// GetRawMetrics handles GET /api/v1/metrics/raw
func (h *Handler) GetRawMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	f, err := parseFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	data, total, err := h.store.QueryRawMetrics(f)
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

func parseFilter(r *http.Request) (store.MetricFilter, error) {
	q := r.URL.Query()
	f := store.MetricFilter{
		ServiceName: q.Get("service"),
		MetricName:  q.Get("metric"),
	}
	var err error
	if fromStr := q.Get("from"); fromStr != "" {
		f.From, err = time.Parse(time.RFC3339, fromStr)
		if err != nil {
			return f, fmt.Errorf("invalid 'from' timestamp (use RFC3339)")
		}
	}
	if toStr := q.Get("to"); toStr != "" {
		f.To, err = time.Parse(time.RFC3339, toStr)
		if err != nil {
			return f, fmt.Errorf("invalid 'to' timestamp (use RFC3339)")
		}
	}
	if limitStr := q.Get("limit"); limitStr != "" {
		n, err := strconv.Atoi(limitStr)
		if err != nil || n <= 0 {
			return f, fmt.Errorf("limit must be a positive integer")
		}
		f.Limit = n
	}
	if offsetStr := q.Get("offset"); offsetStr != "" {
		n, err := strconv.Atoi(offsetStr)
		if err != nil || n < 0 {
			return f, fmt.Errorf("offset must be a non-negative integer")
		}
		f.Offset = n
	}
	return f, nil
}
