// Package api provides typed HTTP client helpers for the dashboard service.
// It calls the existing platform APIs and returns Go structs.
package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// ---- Shared response shapes --------------------------------------------------

// PagedResponse is the standard paginated response from all platform list endpoints.
type PagedResponse[T any] struct {
	Data   []T `json:"data"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// ServiceHealth describes one upstream service's health.
type ServiceHealth struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	URL       string `json:"url"`
	Reachable bool   `json:"reachable"`
}

// Log is a single log entry.
type Log struct {
	ID          int64             `json:"id"`
	ServiceName string            `json:"service_name"`
	Level       string            `json:"level"`
	Category    string            `json:"category"`
	Message     string            `json:"message"`
	TraceID     string            `json:"trace_id,omitempty"`
	SpanID      string            `json:"span_id,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	Timestamp   time.Time         `json:"timestamp"`
}

// AggregatedMetric holds computed statistics for a time window.
type AggregatedMetric struct {
	ID          int64     `json:"id"`
	ServiceName string    `json:"service_name"`
	MetricName  string    `json:"metric_name"`
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
	Count       int64     `json:"count"`
	Sum         float64   `json:"sum"`
	Min         float64   `json:"min"`
	Max         float64   `json:"max"`
	Avg         float64   `json:"avg"`
	P95         float64   `json:"p95"`
	P99         float64   `json:"p99"`
	CreatedAt   time.Time `json:"created_at"`
}

// Anomaly is a detected anomaly.
type Anomaly struct {
	ID          int64      `json:"id"`
	ServiceName string     `json:"service_name"`
	Type        string     `json:"type"`
	Severity    string     `json:"severity"`
	Description string     `json:"description"`
	MetricName  string     `json:"metric_name,omitempty"`
	Value       float64    `json:"value"`
	Threshold   float64    `json:"threshold"`
	DetectedAt  time.Time  `json:"detected_at"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
}

// Alert is an alert triggered by an anomaly.
type Alert struct {
	ID          int64      `json:"id"`
	AnomalyID   int64      `json:"anomaly_id"`
	ServiceName string     `json:"service_name"`
	Title       string     `json:"title"`
	Message     string     `json:"message"`
	Severity    string     `json:"severity"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
}

// Trace is a distributed trace summary.
type Trace struct {
	ID            int64     `json:"id"`
	TraceID       string    `json:"trace_id"`
	ServiceName   string    `json:"service_name"`
	OperationName string    `json:"operation_name"`
	StartTime     time.Time `json:"start_time"`
	EndTime       time.Time `json:"end_time"`
	DurationMs    int64     `json:"duration_ms"`
	Status        string    `json:"status"`
}

// OverviewStats is the computed summary for the overview page.
type OverviewStats struct {
	TotalServices    int
	HealthyServices  int
	UnhealthyServices int
	TotalAlerts      int
	OpenAlerts       int
	CriticalAlerts   int
	AvgResponseMs    float64
	ErrorRate        float64
	Services         []ServiceHealth
	RecentAlerts     []Alert
	AlertsByStatus   map[string]int
	AnomalyBySeverity map[string]int
}

// ---- Client ------------------------------------------------------------------

// Client fetches data from the platform APIs.
type Client struct {
	queryAPIURL   string
	anomalyAPIURL string
	logsAPIURL    string
	metricsAPIURL string
	http          *http.Client
}

// New creates a Client.
func New(queryAPIURL, anomalyAPIURL, logsAPIURL, metricsAPIURL string) *Client {
	return &Client{
		queryAPIURL:   queryAPIURL,
		anomalyAPIURL: anomalyAPIURL,
		logsAPIURL:    logsAPIURL,
		metricsAPIURL: metricsAPIURL,
		http:          &http.Client{Timeout: 10 * time.Second},
	}
}

// ---- Logs --------------------------------------------------------------------

// GetLogs returns a filtered page of log entries.
func (c *Client) GetLogs(service, level, search, traceID, from, to string, limit, offset int) (*PagedResponse[Log], error) {
	params := url.Values{}
	if service != "" { params.Set("service", service) }
	if level != ""   { params.Set("level", level) }
	if search != ""  { params.Set("search", search) }
	if traceID != "" { params.Set("trace_id", traceID) }
	if from != ""    { params.Set("from", from) }
	if to != ""      { params.Set("to", to) }
	if limit > 0     { params.Set("limit", strconv.Itoa(limit)) }
	if offset > 0    { params.Set("offset", strconv.Itoa(offset)) }

	var out PagedResponse[Log]
	err := c.get(c.logsAPIURL+"/api/v1/logs?"+params.Encode(), &out)
	return &out, err
}

// ---- Metrics -----------------------------------------------------------------

// GetMetrics returns aggregated metrics.
func (c *Client) GetMetrics(service, metricName, from, to string, limit int) (*PagedResponse[AggregatedMetric], error) {
	params := url.Values{}
	if service != ""    { params.Set("service", service) }
	if metricName != "" { params.Set("metric", metricName) }
	if from != ""       { params.Set("from", from) }
	if to != ""         { params.Set("to", to) }
	if limit > 0        { params.Set("limit", strconv.Itoa(limit)) }

	var out PagedResponse[AggregatedMetric]
	err := c.get(c.metricsAPIURL+"/api/v1/metrics/aggregations?"+params.Encode(), &out)
	return &out, err
}

// ---- Anomalies & Alerts ------------------------------------------------------

// GetAnomalies returns a filtered page of anomalies.
func (c *Client) GetAnomalies(service, anomalyType, severity, from, to string, resolved *bool, limit, offset int) (*PagedResponse[Anomaly], error) {
	params := url.Values{}
	if service != ""     { params.Set("service", service) }
	if anomalyType != "" { params.Set("type", anomalyType) }
	if severity != ""    { params.Set("severity", severity) }
	if from != ""        { params.Set("from", from) }
	if to != ""          { params.Set("to", to) }
	if resolved != nil   { params.Set("resolved", strconv.FormatBool(*resolved)) }
	if limit > 0         { params.Set("limit", strconv.Itoa(limit)) }
	if offset > 0        { params.Set("offset", strconv.Itoa(offset)) }

	var out PagedResponse[Anomaly]
	err := c.get(c.anomalyAPIURL+"/api/v1/anomalies?"+params.Encode(), &out)
	return &out, err
}

// GetAlerts returns a filtered page of alerts.
func (c *Client) GetAlerts(service, status, severity, from, to string, limit, offset int) (*PagedResponse[Alert], error) {
	params := url.Values{}
	if service != ""  { params.Set("service", service) }
	if status != ""   { params.Set("status", status) }
	if severity != "" { params.Set("severity", severity) }
	if from != ""     { params.Set("from", from) }
	if to != ""       { params.Set("to", to) }
	if limit > 0      { params.Set("limit", strconv.Itoa(limit)) }
	if offset > 0     { params.Set("offset", strconv.Itoa(offset)) }

	var out PagedResponse[Alert]
	err := c.get(c.anomalyAPIURL+"/api/v1/alerts?"+params.Encode(), &out)
	return &out, err
}

// UpdateAlertStatus patches the status of an alert.
func (c *Client) UpdateAlertStatus(alertID int64, status string) error {
	body := fmt.Sprintf(`{"status":%q}`, status)
	req, err := http.NewRequest(http.MethodPatch,
		fmt.Sprintf("%s/api/v1/alerts/%d/status", c.anomalyAPIURL, alertID),
		stringReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return nil
}

// GetAnomalyStats returns summary counts.
func (c *Client) GetAnomalyStats() (map[string]interface{}, error) {
	var out map[string]interface{}
	err := c.get(c.anomalyAPIURL+"/api/v1/stats", &out)
	return out, err
}

// GetServiceHealth probes all service health endpoints.
func (c *Client) GetServiceHealth() ([]ServiceHealth, error) {
	var out struct {
		Services []ServiceHealth `json:"services"`
	}
	err := c.get(c.queryAPIURL+"/api/v1/services/health", &out)
	return out.Services, err
}

// GetOverviewStats assembles all data needed for the overview page.
func (c *Client) GetOverviewStats() (*OverviewStats, error) {
	stats := &OverviewStats{
		AlertsByStatus:    map[string]int{},
		AnomalyBySeverity: map[string]int{},
	}

	// Service health
	services, err := c.GetServiceHealth()
	if err == nil {
		stats.Services = services
		stats.TotalServices = len(services)
		for _, svc := range services {
			if svc.Reachable {
				stats.HealthyServices++
			} else {
				stats.UnhealthyServices++
			}
		}
	}

	// Recent alerts (last hour)
	from := time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)
	alerts, err := c.GetAlerts("", "", "", from, "", 20, 0)
	if err == nil {
		stats.RecentAlerts = alerts.Data
	}

	// Anomaly stats
	anomalyStats, err := c.GetAnomalyStats()
	if err == nil {
		if bySev, ok := anomalyStats["anomalies_by_severity"].(map[string]interface{}); ok {
			for k, v := range bySev {
				if n, ok := v.(float64); ok {
					stats.AnomalyBySeverity[k] = int(n)
				}
			}
		}
		if byStatus, ok := anomalyStats["alerts_by_status"].(map[string]interface{}); ok {
			for k, v := range byStatus {
				if n, ok := v.(float64); ok {
					stats.AlertsByStatus[k] = int(n)
				}
			}
		}
	}

	stats.OpenAlerts = stats.AlertsByStatus["open"]
	for _, n := range stats.AlertsByStatus {
		stats.TotalAlerts += n
	}
	if critical, err := c.GetAlerts("", "open", "critical", "", "", 1, 0); err == nil {
		stats.CriticalAlerts = critical.Total
	}

	// Error rate over the last five minutes, from stored logs.
	logsFrom := time.Now().UTC().Add(-5 * time.Minute).Format(time.RFC3339)
	if totals, err := c.GetLogs("", "", "", "", logsFrom, "", 1, 0); err == nil && totals.Total > 0 {
		if errors, err := c.GetLogs("", "error", "", "", logsFrom, "", 1, 0); err == nil {
			stats.ErrorRate = float64(errors.Total) / float64(totals.Total) * 100
		}
	}

	// Average response time (last 30 minutes)
	fromMetric := time.Now().UTC().Add(-30 * time.Minute).Format(time.RFC3339)
	metrics, err := c.GetMetrics("", "response_time", fromMetric, "", 100)
	if err == nil && len(metrics.Data) > 0 {
		var sum float64
		for _, m := range metrics.Data {
			sum += m.Avg
		}
		stats.AvgResponseMs = sum / float64(len(metrics.Data))
	}

	return stats, nil
}

// ---- Traces ------------------------------------------------------------------

// GetTraces returns logs that contain trace IDs (used as a trace summary list).
func (c *Client) GetTraces(service, traceID, from, to string, limit, offset int) (*PagedResponse[Log], error) {
	params := url.Values{}
	if service != "" { params.Set("service", service) }
	if traceID != "" { params.Set("trace_id", traceID) }
	if from != ""    { params.Set("from", from) }
	if to != ""      { params.Set("to", to) }
	if limit > 0     { params.Set("limit", strconv.Itoa(limit)) }
	if offset > 0    { params.Set("offset", strconv.Itoa(offset)) }
	params.Set("category", "access") // trace logs are categorised as access

	var out PagedResponse[Log]
	err := c.get(c.logsAPIURL+"/api/v1/logs?"+params.Encode(), &out)
	return &out, err
}

// ---- Helpers -----------------------------------------------------------------

func (c *Client) get(rawURL string, dest interface{}) error {
	resp, err := c.http.Get(rawURL)
	if err != nil {
		return fmt.Errorf("GET %s: %w", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s returned %d", rawURL, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	return json.Unmarshal(body, dest)
}

func stringReader(s string) io.Reader {
	return &stringReadCloser{data: []byte(s), pos: 0}
}

type stringReadCloser struct {
	data []byte
	pos  int
}

func (s *stringReadCloser) Read(p []byte) (n int, err error) {
	if s.pos >= len(s.data) {
		return 0, io.EOF
	}
	n = copy(p, s.data[s.pos:])
	s.pos += n
	return n, nil
}
