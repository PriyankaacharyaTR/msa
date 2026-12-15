// Package store provides HTTP client helpers for fetching data from sibling services.
package store

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client is a typed HTTP client for sibling service calls.
type Client struct {
	logsURL      string
	metricsURL   string
	anomalyURL   string
	telemetryURL string
	http         *http.Client
}

// New creates a Client.
func New(logsURL, metricsURL, anomalyURL, telemetryURL string) *Client {
	return &Client{
		logsURL:      logsURL,
		metricsURL:   metricsURL,
		anomalyURL:   anomalyURL,
		telemetryURL: telemetryURL,
		http:         &http.Client{Timeout: 10 * time.Second},
	}
}

// QueryParams holds common time-range and pagination parameters.
type QueryParams struct {
	ServiceName string
	From        time.Time
	To          time.Time
	Limit       int
	Offset      int
}

// RawResponse is a generic paginated response from a sibling service.
type RawResponse struct {
	Data   json.RawMessage `json:"data"`
	Total  int             `json:"total"`
	Limit  int             `json:"limit"`
	Offset int             `json:"offset"`
}

// GetLogs fetches logs from the log-processing service.
func (c *Client) GetLogs(p QueryParams, level, search, traceID string) (*RawResponse, error) {
	url := buildURL(c.logsURL+"/api/v1/logs", p)
	if level != "" {
		url += "&level=" + level
	}
	if search != "" {
		url += "&search=" + search
	}
	if traceID != "" {
		url += "&trace_id=" + traceID
	}
	return c.fetchRaw(url)
}

// GetMetricAggregations fetches aggregated metrics from the metrics-aggregation service.
func (c *Client) GetMetricAggregations(p QueryParams, metricName string) (*RawResponse, error) {
	url := buildURL(c.metricsURL+"/api/v1/metrics/aggregations", p)
	if metricName != "" {
		url += "&metric=" + metricName
	}
	return c.fetchRaw(url)
}

// GetAnomalies fetches anomalies from the anomaly-detection service.
func (c *Client) GetAnomalies(p QueryParams, anomalyType, severity string) (*RawResponse, error) {
	url := buildURL(c.anomalyURL+"/api/v1/anomalies", p)
	if anomalyType != "" {
		url += "&type=" + anomalyType
	}
	if severity != "" {
		url += "&severity=" + severity
	}
	return c.fetchRaw(url)
}

// GetAlerts fetches alerts from the anomaly-detection service.
func (c *Client) GetAlerts(p QueryParams, status, severity string) (*RawResponse, error) {
	url := buildURL(c.anomalyURL+"/api/v1/alerts", p)
	if status != "" {
		url += "&status=" + status
	}
	if severity != "" {
		url += "&severity=" + severity
	}
	return c.fetchRaw(url)
}

// ServiceHealth describes one service's health in the summary.
type ServiceHealth struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	URL       string `json:"url"`
	Reachable bool   `json:"reachable"`
}

// GetServiceHealthSummary probes health endpoints of all sibling services.
func (c *Client) GetServiceHealthSummary() []ServiceHealth {
	services := []struct {
		name string
		url  string
	}{
		{"telemetry-ingestion", c.telemetryURL},
		{"log-processing", c.logsURL},
		{"metrics-aggregation", c.metricsURL},
		{"anomaly-detection", c.anomalyURL},
	}

	results := make([]ServiceHealth, 0, len(services))
	for _, svc := range services {
		h := ServiceHealth{Name: svc.name, URL: svc.url + "/health"}
		resp, err := c.http.Get(svc.url + "/health")
		if err != nil {
			h.Status = "unreachable"
			h.Reachable = false
		} else {
			resp.Body.Close()
			h.Reachable = resp.StatusCode == http.StatusOK
			if h.Reachable {
				h.Status = "healthy"
			} else {
				h.Status = "degraded"
			}
		}
		results = append(results, h)
	}
	return results
}

func (c *Client) fetchRaw(url string) (*RawResponse, error) {
	resp, err := c.http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s returned %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	var result RawResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}
	return &result, nil
}

// buildURL constructs a base URL with common query parameters.
func buildURL(base string, p QueryParams) string {
	url := base + "?"
	if p.ServiceName != "" {
		url += "service=" + p.ServiceName + "&"
	}
	if !p.From.IsZero() {
		url += "from=" + p.From.Format(time.RFC3339) + "&"
	}
	if !p.To.IsZero() {
		url += "to=" + p.To.Format(time.RFC3339) + "&"
	}
	if p.Limit > 0 {
		url += fmt.Sprintf("limit=%d&", p.Limit)
	}
	if p.Offset > 0 {
		url += fmt.Sprintf("offset=%d&", p.Offset)
	}
	return url
}
