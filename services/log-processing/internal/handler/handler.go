// Package handler implements HTTP request handlers for the log processing service.
package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"observability/log-processing/internal/store"
)

// Handler holds service dependencies.
type Handler struct {
	store *store.Store
}

// New creates a Handler.
func New(s *store.Store) *Handler {
	return &Handler{store: s}
}

// writeJSON writes a JSON-encoded response.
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
		"service":   "log-processing",
		"status":    "ok",
		"timestamp": time.Now().UTC(),
	})
}

// SearchLogs handles GET /api/v1/logs
// Query params: service, level, category, search, trace_id, from, to, limit, offset
func (h *Handler) SearchLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	q := r.URL.Query()
	f := store.LogFilter{
		ServiceName: q.Get("service"),
		Level:       q.Get("level"),
		Category:    q.Get("category"),
		Search:      q.Get("search"),
		TraceID:     q.Get("trace_id"),
	}

	if fromStr := q.Get("from"); fromStr != "" {
		t, err := time.Parse(time.RFC3339, fromStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid 'from' timestamp (use RFC3339)")
			return
		}
		f.From = t
	}
	if toStr := q.Get("to"); toStr != "" {
		t, err := time.Parse(time.RFC3339, toStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid 'to' timestamp (use RFC3339)")
			return
		}
		f.To = t
	}
	if limitStr := q.Get("limit"); limitStr != "" {
		n, err := strconv.Atoi(limitStr)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		f.Limit = n
	}
	if offsetStr := q.Get("offset"); offsetStr != "" {
		n, err := strconv.Atoi(offsetStr)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "offset must be a non-negative integer")
			return
		}
		f.Offset = n
	}

	logs, total, err := h.store.SearchLogs(f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "query failed: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"data":   logs,
		"total":  total,
		"limit":  f.Limit,
		"offset": f.Offset,
	})
}
