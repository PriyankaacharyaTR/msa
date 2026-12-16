// Package handler serves the Datastar dashboard pages and SSE streams.
package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"html/template"
	"time"

	"observability/dashboard/internal/api"
)

// Handler serves dashboard pages and API proxy endpoints.
type Handler struct {
	client    *api.Client
	templates map[string]*template.Template
}

// New creates a Handler.
func New(client *api.Client, templates map[string]*template.Template) *Handler {
	return &Handler{client: client, templates: templates}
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

func (h *Handler) renderPage(w http.ResponseWriter, name string, data interface{}) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	tmpl, ok := h.templates[name]
	if !ok {
		http.Error(w, fmt.Sprintf("template not found: %s", name), http.StatusInternalServerError)
		return
	}
	if err := tmpl.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
	}
}

// ---- HTML pages --------------------------------------------------------------

// Index redirects to the overview page.
func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/overview", http.StatusFound)
}

// Overview serves Page 1 — platform summary.
func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	stats, err := h.client.GetOverviewStats()
	if err != nil {
		stats = &api.OverviewStats{
			AlertsByStatus:    map[string]int{},
			AnomalyBySeverity: map[string]int{},
		}
	}
	h.renderPage(w, "overview.html", map[string]interface{}{
		"Page":  "overview",
		"Stats": stats,
		"Now":   time.Now().UTC(),
	})
}

// Services serves Page 2 — per-service monitoring.
func (h *Handler) Services(w http.ResponseWriter, r *http.Request) {
	services, _ := h.client.GetServiceHealth()
	h.renderPage(w, "services.html", map[string]interface{}{
		"Page":     "services",
		"Services": services,
		"Now":      time.Now().UTC(),
	})
}

// Logs serves Page 3 — log explorer.
func (h *Handler) Logs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limitN, _ := strconv.Atoi(q.Get("limit"))
	if limitN <= 0 { limitN = 50 }
	offsetN, _ := strconv.Atoi(q.Get("offset"))

	logs, err := h.client.GetLogs(
		q.Get("service"), q.Get("level"), q.Get("search"),
		q.Get("trace_id"), q.Get("from"), q.Get("to"),
		limitN, offsetN,
	)
	if err != nil || logs == nil {
		log.Printf("[dashboard] logs fetch failed: %v", err)
		logs = &api.PagedResponse[api.Log]{}
	}

	h.renderPage(w, "logs.html", map[string]interface{}{
		"Page":    "logs",
		"Logs":    logs,
		"Filters": q,
		"Now":     time.Now().UTC(),
	})
}

// Metrics serves Page 4 — metrics explorer.
func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limitN, _ := strconv.Atoi(q.Get("limit"))
	if limitN <= 0 { limitN = 100 }
	from := q.Get("from")
	if from == "" {
		from = time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)
	}
	metrics, err := h.client.GetMetrics(q.Get("service"), q.Get("metric"), from, q.Get("to"), limitN)
	if err != nil || metrics == nil {
		log.Printf("[dashboard] metrics fetch failed: %v", err)
		metrics = &api.PagedResponse[api.AggregatedMetric]{}
	}
	h.renderPage(w, "metrics.html", map[string]interface{}{
		"Page":    "metrics",
		"Metrics": metrics,
		"Filters": q,
		"Now":     time.Now().UTC(),
	})
}

// Traces serves Page 5 — distributed tracing.
func (h *Handler) Traces(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limitN, _ := strconv.Atoi(q.Get("limit"))
	if limitN <= 0 { limitN = 50 }
	offsetN, _ := strconv.Atoi(q.Get("offset"))

	traces, err := h.client.GetTraces(q.Get("service"), q.Get("trace_id"), q.Get("from"), q.Get("to"), limitN, offsetN)
	if err != nil || traces == nil {
		log.Printf("[dashboard] traces fetch failed: %v", err)
		traces = &api.PagedResponse[api.Log]{}
	}
	h.renderPage(w, "traces.html", map[string]interface{}{
		"Page":    "traces",
		"Traces":  traces,
		"Filters": q,
		"Now":     time.Now().UTC(),
	})
}

// Alerts serves Page 6 — alert management.
func (h *Handler) Alerts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limitN, _ := strconv.Atoi(q.Get("limit"))
	if limitN <= 0 { limitN = 50 }

	alerts, err := h.client.GetAlerts(
		q.Get("service"), q.Get("status"), q.Get("severity"),
		q.Get("from"), q.Get("to"), limitN, 0,
	)
	if err != nil || alerts == nil {
		log.Printf("[dashboard] alerts fetch failed: %v", err)
		alerts = &api.PagedResponse[api.Alert]{}
	}
	h.renderPage(w, "alerts.html", map[string]interface{}{
		"Page":    "alerts",
		"Alerts":  alerts,
		"Filters": q,
		"Now":     time.Now().UTC(),
	})
}

// ---- JSON API endpoints (used by Datastar reactive updates) ------------------

// APIOverview returns the overview stats as JSON.
func (h *Handler) APIOverview(w http.ResponseWriter, r *http.Request) {
	stats, err := h.client.GetOverviewStats()
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// APILogs returns logs as JSON.
func (h *Handler) APILogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limitN, _ := strconv.Atoi(q.Get("limit"))
	if limitN <= 0 { limitN = 50 }
	offsetN, _ := strconv.Atoi(q.Get("offset"))
	data, err := h.client.GetLogs(q.Get("service"), q.Get("level"), q.Get("search"),
		q.Get("trace_id"), q.Get("from"), q.Get("to"), limitN, offsetN)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// APIMetrics returns metrics as JSON.
func (h *Handler) APIMetrics(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limitN, _ := strconv.Atoi(q.Get("limit"))
	if limitN <= 0 { limitN = 200 }
	from := q.Get("from")
	if from == "" {
		from = time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)
	}
	data, err := h.client.GetMetrics(q.Get("service"), q.Get("metric"), from, q.Get("to"), limitN)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// APIAnomalies returns anomalies as JSON.
func (h *Handler) APIAnomalies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limitN, _ := strconv.Atoi(q.Get("limit"))
	if limitN <= 0 { limitN = 50 }
	offsetN, _ := strconv.Atoi(q.Get("offset"))
	data, err := h.client.GetAnomalies(q.Get("service"), q.Get("type"), q.Get("severity"),
		q.Get("from"), q.Get("to"), nil, limitN, offsetN)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// APIAlerts returns alerts as JSON.
func (h *Handler) APIAlerts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limitN, _ := strconv.Atoi(q.Get("limit"))
	if limitN <= 0 { limitN = 50 }
	offsetN, _ := strconv.Atoi(q.Get("offset"))
	data, err := h.client.GetAlerts(q.Get("service"), q.Get("status"), q.Get("severity"),
		q.Get("from"), q.Get("to"), limitN, offsetN)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// APIUpdateAlert handles PATCH /api/alerts/{id}/status
func (h *Handler) APIUpdateAlert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	idStr := extractSeg(r.URL.Path, 2)
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid alert id")
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := h.client.UpdateAlertStatus(id, body.Status); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// APIServices returns service health as JSON.
func (h *Handler) APIServices(w http.ResponseWriter, r *http.Request) {
	data, err := h.client.GetServiceHealth()
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// ---- SSE stream --------------------------------------------------------------

// SSEStream handles GET /api/sse — streams live platform stats every 10 seconds.
// Datastar subscribes to this endpoint to refresh dashboard data.
func (h *Handler) SSEStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	send := func(eventName string, data interface{}) {
		payload, err := json.Marshal(data)
		if err != nil {
			return
		}
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventName, payload)
		flusher.Flush()
	}

	// Initial push
	if stats, err := h.client.GetOverviewStats(); err == nil {
		send("overview", stats)
	}

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	ctx := r.Context()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if stats, err := h.client.GetOverviewStats(); err == nil {
				send("overview", stats)
			}
			// Also stream recent alerts
			if alerts, err := h.client.GetAlerts("", "open", "", "", "", 10, 0); err == nil {
				send("alerts", alerts)
			}
		}
	}
}

// Health handles GET /health
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"service":   "dashboard",
		"status":    "ok",
		"timestamp": time.Now().UTC(),
	})
}

func extractSeg(path string, n int) string {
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
