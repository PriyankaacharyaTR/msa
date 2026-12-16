// Package detector implements rule-based anomaly detection logic.
//
// Supported rule types:
//   - high_response_time  (P95 response_time > threshold ms)
//   - error_rate          (error log % > threshold)
//   - high_cpu            (cpu_utilization metric > threshold %)
//   - high_memory         (memory_utilization metric > threshold %)
//   - traffic_spike       (request count > baseline × ratio)
//   - service_unavailable (health endpoint unreachable)
//
// Deduplication: a new anomaly/alert is suppressed if the same service+type
// was already alerted within the configured deduplication window.
package detector

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"observability/anomaly-detection/internal/store"
)

// ---- JSON shapes returned by sibling services --------------------------------

type aggregatedMetric struct {
	ServiceName string    `json:"service_name"`
	MetricName  string    `json:"metric_name"`
	Avg         float64   `json:"avg"`
	Max         float64   `json:"max"`
	P95         float64   `json:"p95"`
	Count       int64     `json:"count"`
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
}

type metricsResponse struct {
	Data  []aggregatedMetric `json:"data"`
	Total int                `json:"total"`
}

type logsResponse struct {
	Total int `json:"total"`
}

// ---- Thresholds --------------------------------------------------------------

// Thresholds holds all configurable detection parameters.
type Thresholds struct {
	HighResponseTimeMs  float64
	ErrorRatePercent    float64
	CPUPercent          float64
	MemoryPercent       float64
	TrafficSpikeRatio   float64
	DedupeWindowSeconds int
}

// ---- Deduplication -----------------------------------------------------------

// dedupeKey uniquely identifies an ongoing anomaly condition.
type dedupeKey struct {
	serviceName string
	anomalyType string
}

// dedupeState tracks the last alert time for a given condition.
type dedupeState struct {
	mu      sync.Mutex
	lastAt  map[dedupeKey]time.Time
	window  time.Duration
}

func newDedupeState(windowSecs int) *dedupeState {
	return &dedupeState{
		lastAt: make(map[dedupeKey]time.Time),
		window: time.Duration(windowSecs) * time.Second,
	}
}

// allow returns true if a new alert should be generated (not suppressed).
func (d *dedupeState) allow(service, anomalyType string) bool {
	key := dedupeKey{service, anomalyType}
	d.mu.Lock()
	defer d.mu.Unlock()
	last, seen := d.lastAt[key]
	if !seen || time.Since(last) > d.window {
		d.lastAt[key] = time.Now()
		return true
	}
	return false
}

// ---- Detector ----------------------------------------------------------------

// Detector polls sibling services and runs all rule evaluators.
type Detector struct {
	store             *store.Store
	metricsServiceURL string
	logsServiceURL    string
	telemetryURL      string
	queryAPIURL       string
	dashboardURL      string
	thresholds        Thresholds
	client            *http.Client
	dedupe            *dedupeState

	// rolling baseline for traffic-spike detection (map[service]avgCountPerWindow)
	trafficBaseline map[string]float64
	trafficMu       sync.Mutex

	// consecutive health-check misses per service, so a single transient
	// timeout does not raise a service_unavailable alert
	healthMisses map[string]int
}

// New creates a Detector.
func New(s *store.Store, metricsURL, logsURL string, t Thresholds) *Detector {
	return &Detector{
		store:             s,
		metricsServiceURL: metricsURL,
		logsServiceURL:    logsURL,
		telemetryURL:      getEnv("TELEMETRY_INGESTION_URL", "http://localhost:8080"),
		queryAPIURL:       getEnv("QUERY_API_URL", "http://localhost:8084"),
		dashboardURL:      getEnv("DASHBOARD_URL", "http://localhost:8085"),
		thresholds:        t,
		client:            &http.Client{Timeout: 3 * time.Second},
		dedupe:            newDedupeState(t.DedupeWindowSeconds),
		trafficBaseline:   make(map[string]float64),
		healthMisses:      make(map[string]int),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// EvaluateAll runs all six detectors for the most recent evaluation window.
func (d *Detector) EvaluateAll() {
	to := time.Now().UTC()
	from := to.Add(-5 * time.Minute)

	d.detectHighResponseTimes(from, to)
	d.detectErrorRates(from, to)
	d.detectHighCPU(from, to)
	d.detectHighMemory(from, to)
	d.detectTrafficSpikes(from, to)
	d.detectServiceUnavailability()
}

// ---- Rule: high response time ------------------------------------------------

func (d *Detector) detectHighResponseTimes(from, to time.Time) {
	url := fmt.Sprintf("%s/api/v1/metrics/aggregations?metric=response_time&from=%s&to=%s&limit=200",
		d.metricsServiceURL, from.Format(time.RFC3339), to.Format(time.RFC3339))
	var resp metricsResponse
	if err := d.getJSON(url, &resp); err != nil {
		log.Printf("[detector] fetch response_time: %v", err)
		return
	}
	for _, m := range resp.Data {
		if m.P95 <= d.thresholds.HighResponseTimeMs {
			continue
		}
		if !d.dedupe.allow(m.ServiceName, "high_response_time") {
			continue
		}
		severity := responseTimeSeverity(m.P95, d.thresholds.HighResponseTimeMs)
		desc := fmt.Sprintf("P95 response time %.0f ms exceeds threshold %.0f ms on service %s",
			m.P95, d.thresholds.HighResponseTimeMs, m.ServiceName)
		d.emit(m.ServiceName, "high_response_time", severity, desc, "response_time", m.P95, d.thresholds.HighResponseTimeMs)
	}
}

// ---- Rule: error rate --------------------------------------------------------

func (d *Detector) detectErrorRates(from, to time.Time) {
	totalURL := fmt.Sprintf("%s/api/v1/logs?from=%s&to=%s&limit=1",
		d.logsServiceURL, from.Format(time.RFC3339), to.Format(time.RFC3339))
	var totalResp logsResponse
	if err := d.getJSON(totalURL, &totalResp); err != nil {
		log.Printf("[detector] fetch total logs: %v", err)
		return
	}
	total := totalResp.Total
	if total == 0 {
		return
	}
	errorURL := fmt.Sprintf("%s/api/v1/logs?from=%s&to=%s&level=error&limit=1",
		d.logsServiceURL, from.Format(time.RFC3339), to.Format(time.RFC3339))
	var errResp logsResponse
	if err := d.getJSON(errorURL, &errResp); err != nil {
		log.Printf("[detector] fetch error logs: %v", err)
		return
	}
	errorRate := float64(errResp.Total) / float64(total) * 100.0
	if errorRate <= d.thresholds.ErrorRatePercent {
		return
	}
	if !d.dedupe.allow("platform", "error_rate") {
		return
	}
	severity := errorRateSeverity(errorRate, d.thresholds.ErrorRatePercent)
	desc := fmt.Sprintf("Error rate %.1f%% exceeds threshold %.1f%% (errors=%d total=%d)",
		errorRate, d.thresholds.ErrorRatePercent, errResp.Total, total)
	d.emit("platform", "error_rate", severity, desc, "error_rate", errorRate, d.thresholds.ErrorRatePercent)
}

// ---- Rule: high CPU utilization ---------------------------------------------

func (d *Detector) detectHighCPU(from, to time.Time) {
	url := fmt.Sprintf("%s/api/v1/metrics/aggregations?metric=cpu_utilization&from=%s&to=%s&limit=200",
		d.metricsServiceURL, from.Format(time.RFC3339), to.Format(time.RFC3339))
	var resp metricsResponse
	if err := d.getJSON(url, &resp); err != nil {
		log.Printf("[detector] fetch cpu_utilization: %v", err)
		return
	}
	for _, m := range resp.Data {
		if m.Avg <= d.thresholds.CPUPercent {
			continue
		}
		if !d.dedupe.allow(m.ServiceName, "high_cpu") {
			continue
		}
		severity := utilizationSeverity(m.Avg, d.thresholds.CPUPercent)
		desc := fmt.Sprintf("Average CPU utilization %.1f%% exceeds threshold %.0f%% on service %s",
			m.Avg, d.thresholds.CPUPercent, m.ServiceName)
		d.emit(m.ServiceName, "high_cpu", severity, desc, "cpu_utilization", m.Avg, d.thresholds.CPUPercent)
	}
}

// ---- Rule: high memory utilization ------------------------------------------

func (d *Detector) detectHighMemory(from, to time.Time) {
	url := fmt.Sprintf("%s/api/v1/metrics/aggregations?metric=memory_utilization&from=%s&to=%s&limit=200",
		d.metricsServiceURL, from.Format(time.RFC3339), to.Format(time.RFC3339))
	var resp metricsResponse
	if err := d.getJSON(url, &resp); err != nil {
		log.Printf("[detector] fetch memory_utilization: %v", err)
		return
	}
	for _, m := range resp.Data {
		if m.Avg <= d.thresholds.MemoryPercent {
			continue
		}
		if !d.dedupe.allow(m.ServiceName, "high_memory") {
			continue
		}
		severity := utilizationSeverity(m.Avg, d.thresholds.MemoryPercent)
		desc := fmt.Sprintf("Average memory utilization %.1f%% exceeds threshold %.0f%% on service %s",
			m.Avg, d.thresholds.MemoryPercent, m.ServiceName)
		d.emit(m.ServiceName, "high_memory", severity, desc, "memory_utilization", m.Avg, d.thresholds.MemoryPercent)
	}
}

// ---- Rule: traffic spike -----------------------------------------------------

func (d *Detector) detectTrafficSpikes(from, to time.Time) {
	url := fmt.Sprintf("%s/api/v1/metrics/aggregations?metric=request_count&from=%s&to=%s&limit=200",
		d.metricsServiceURL, from.Format(time.RFC3339), to.Format(time.RFC3339))
	var resp metricsResponse
	if err := d.getJSON(url, &resp); err != nil {
		return // metric may not exist yet; not an error
	}

	d.trafficMu.Lock()
	defer d.trafficMu.Unlock()

	for _, m := range resp.Data {
		current := float64(m.Count)
		baseline, seen := d.trafficBaseline[m.ServiceName]
		if !seen {
			d.trafficBaseline[m.ServiceName] = current
			continue
		}
		// Update rolling baseline (EMA with alpha=0.3)
		d.trafficBaseline[m.ServiceName] = 0.7*baseline + 0.3*current

		if baseline == 0 || current <= baseline*d.thresholds.TrafficSpikeRatio {
			continue
		}
		if !d.dedupe.allow(m.ServiceName, "traffic_spike") {
			continue
		}
		ratio := current / baseline
		desc := fmt.Sprintf("Traffic spike: request count %.0f is %.1fx baseline %.0f on service %s",
			current, ratio, baseline, m.ServiceName)
		d.emit(m.ServiceName, "traffic_spike", "high", desc, "request_count", current, baseline*d.thresholds.TrafficSpikeRatio)
	}
}

// ---- Rule: service unavailability -------------------------------------------

// detectServiceUnavailability probes platform health endpoints. A service must
// miss two consecutive evaluations before an alert fires, and alerts are
// auto-resolved once the service answers again so the dashboards always
// reflect the current state.
func (d *Detector) detectServiceUnavailability() {
	endpoints := map[string]string{
		"telemetry-ingestion":  d.telemetryURL + "/health",
		"log-processing":       d.logsServiceURL + "/health",
		"metrics-aggregation":  d.metricsServiceURL + "/health",
		"query-api":            d.queryAPIURL + "/health",
		"dashboard":            d.dashboardURL + "/health",
	}
	for svcName, url := range endpoints {
		healthy := false
		if resp, err := d.client.Get(url); err == nil {
			resp.Body.Close()
			healthy = resp.StatusCode == http.StatusOK
		}
		if healthy {
			d.healthMisses[svcName] = 0
			if resolved, err := d.store.ResolveServiceConditions(svcName, "service_unavailable"); err == nil && resolved > 0 {
				log.Printf("[detector] resolved %d service_unavailable alert(s) for %s", resolved, svcName)
			}
			continue
		}
		d.healthMisses[svcName]++
		if d.healthMisses[svcName] < 2 {
			continue
		}
		if !d.dedupe.allow(svcName, "service_unavailable") {
			continue
		}
		desc := fmt.Sprintf("Service %s failed health checks on two consecutive evaluations", svcName)
		d.emit(svcName, "service_unavailable", "critical", desc, "", 0, 0)
	}
}

// ---- Shared emit helper ------------------------------------------------------

func (d *Detector) emit(serviceName, anomalyType, severity, description, metricName string, value, threshold float64) {
	anomaly := &store.Anomaly{
		ServiceName: serviceName,
		Type:        anomalyType,
		Severity:    severity,
		Description: description,
		MetricName:  metricName,
		Value:       value,
		Threshold:   threshold,
		DetectedAt:  time.Now().UTC(),
	}
	anomalyID, err := d.store.InsertAnomaly(anomaly)
	if err != nil {
		log.Printf("[detector] insert anomaly: %v", err)
		return
	}
	alert := &store.Alert{
		ServiceName: serviceName,
		Title:       fmt.Sprintf("[%s] %s on %s", severity, anomalyType, serviceName),
		Message:     description,
		Severity:    severity,
	}
	alertID, err := d.store.InsertAlert(anomalyID, alert)
	if err != nil {
		log.Printf("[detector] insert alert: %v", err)
		return
	}
	log.Printf("[detector] anomaly=%d alert=%d type=%s service=%s severity=%s",
		anomalyID, alertID, anomalyType, serviceName, severity)
}

func (d *Detector) getJSON(url string, dest interface{}) error {
	resp, err := d.client.Get(url)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s returned %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	return json.Unmarshal(body, dest)
}

// ---- Severity mappings -------------------------------------------------------

func responseTimeSeverity(observed, threshold float64) string {
	r := observed / threshold
	switch {
	case r >= 5:
		return "critical"
	case r >= 3:
		return "high"
	case r >= 1.5:
		return "medium"
	default:
		return "low"
	}
}

func errorRateSeverity(rate, threshold float64) string {
	r := rate / threshold
	switch {
	case r >= 10:
		return "critical"
	case r >= 5:
		return "high"
	case r >= 2:
		return "medium"
	default:
		return "low"
	}
}

func utilizationSeverity(value, threshold float64) string {
	r := value / threshold
	switch {
	case r >= 1.3:
		return "critical"
	case r >= 1.15:
		return "high"
	case r >= 1.0:
		return "medium"
	default:
		return "low"
	}
}
