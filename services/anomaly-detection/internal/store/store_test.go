// Package store_test tests SQLite persistence for anomalies and alerts
// using an in-memory database (file::memory:?cache=shared).
package store_test

import (
	"os"
	"testing"
	"time"

	"observability/anomaly-detection/internal/store"
)

func tmpDB(t *testing.T) *store.Store {
	t.Helper()
	f, err := os.CreateTemp("", "anomaly-test-*.db")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Cleanup(func() { os.Remove(f.Name()) })

	s, err := store.New(f.Name())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestInsertAndQueryAnomaly(t *testing.T) {
	s := tmpDB(t)

	a := &store.Anomaly{
		ServiceName: "payment-service",
		Type:        "high_response_time",
		Severity:    "high",
		Description: "P95 latency exceeded 2000ms",
		MetricName:  "response_time",
		Value:       4500.0,
		Threshold:   2000.0,
		DetectedAt:  time.Now().UTC(),
	}
	id, err := s.InsertAnomaly(a)
	if err != nil {
		t.Fatalf("InsertAnomaly: %v", err)
	}
	if id <= 0 {
		t.Errorf("expected positive ID, got %d", id)
	}

	anomalies, total, err := s.QueryAnomalies(store.AnomalyFilter{ServiceName: "payment-service"})
	if err != nil {
		t.Fatalf("QueryAnomalies: %v", err)
	}
	if total != 1 {
		t.Errorf("expected 1 anomaly, got %d", total)
	}
	if anomalies[0].Type != "high_response_time" {
		t.Errorf("anomaly type: got %q, want high_response_time", anomalies[0].Type)
	}
}

func TestInsertAlertAndUpdateStatus(t *testing.T) {
	s := tmpDB(t)

	anomalyID, _ := s.InsertAnomaly(&store.Anomaly{
		ServiceName: "order-service",
		Type:        "error_rate",
		Severity:    "critical",
		Description: "error rate 45%",
		DetectedAt:  time.Now().UTC(),
	})

	al := &store.Alert{
		ServiceName: "order-service",
		Title:       "[critical] error_rate on order-service",
		Message:     "error rate 45%",
		Severity:    "critical",
	}
	alertID, err := s.InsertAlert(anomalyID, al)
	if err != nil {
		t.Fatalf("InsertAlert: %v", err)
	}

	// Verify it was stored as open
	alerts, _, _ := s.QueryAlerts(store.AlertFilter{Status: "open"})
	if len(alerts) == 0 {
		t.Fatal("expected at least one open alert")
	}

	// Acknowledge
	if err := s.UpdateAlertStatus(alertID, "acknowledged"); err != nil {
		t.Fatalf("UpdateAlertStatus acknowledge: %v", err)
	}
	alerts, _, _ = s.QueryAlerts(store.AlertFilter{Status: "acknowledged"})
	if len(alerts) == 0 {
		t.Error("expected acknowledged alert")
	}

	// Resolve
	if err := s.UpdateAlertStatus(alertID, "resolved"); err != nil {
		t.Fatalf("UpdateAlertStatus resolve: %v", err)
	}
	alerts, _, _ = s.QueryAlerts(store.AlertFilter{Status: "resolved"})
	if len(alerts) == 0 {
		t.Error("expected resolved alert")
	}
	if alerts[0].ResolvedAt == nil {
		t.Error("expected resolved_at to be set on resolution")
	}
}

func TestAnomalyStatsGroupBySeverity(t *testing.T) {
	s := tmpDB(t)

	for _, sev := range []string{"low", "medium", "high", "critical"} {
		s.InsertAnomaly(&store.Anomaly{
			ServiceName: "svc",
			Type:        "error_rate",
			Severity:    sev,
			Description: "test",
			DetectedAt:  time.Now().UTC(),
		})
	}

	stats, err := s.AnomalyStats()
	if err != nil {
		t.Fatalf("AnomalyStats: %v", err)
	}
	for _, sev := range []string{"low", "medium", "high", "critical"} {
		if stats[sev] != 1 {
			t.Errorf("severity %q count: got %d, want 1", sev, stats[sev])
		}
	}
}

func TestAlertSummaryByStatus(t *testing.T) {
	s := tmpDB(t)

	anomalyID, _ := s.InsertAnomaly(&store.Anomaly{
		ServiceName: "svc", Type: "high_cpu",
		Severity: "high", Description: "d", DetectedAt: time.Now().UTC(),
	})
	s.InsertAlert(anomalyID, &store.Alert{
		ServiceName: "svc", Title: "t", Message: "m", Severity: "high",
	})

	summary, err := s.AlertSummary()
	if err != nil {
		t.Fatalf("AlertSummary: %v", err)
	}
	if summary["open"] != 1 {
		t.Errorf("expected 1 open alert, got %d", summary["open"])
	}
}

func TestQueryAnomalies_FiltersWork(t *testing.T) {
	s := tmpDB(t)

	for _, typ := range []string{"high_response_time", "error_rate", "high_cpu"} {
		s.InsertAnomaly(&store.Anomaly{
			ServiceName: "svc", Type: typ,
			Severity: "medium", Description: "d", DetectedAt: time.Now().UTC(),
		})
	}

	// Filter by type
	res, total, _ := s.QueryAnomalies(store.AnomalyFilter{Type: "high_cpu"})
	if total != 1 || res[0].Type != "high_cpu" {
		t.Errorf("type filter: got %d results", total)
	}

	// Filter by severity
	res, total, _ = s.QueryAnomalies(store.AnomalyFilter{Severity: "medium"})
	if total != 3 {
		t.Errorf("severity filter: got %d, want 3", total)
	}
	_ = res
}

func TestUpsertThreshold(t *testing.T) {
	s := tmpDB(t)

	th := &store.Threshold{
		ServiceName: "api-gateway",
		RuleType:    "high_response_time",
		Threshold:   1500.0,
		Enabled:     true,
	}
	if err := s.UpsertThreshold(th); err != nil {
		t.Fatalf("UpsertThreshold insert: %v", err)
	}

	// Upsert again (update)
	th.Threshold = 2500.0
	if err := s.UpsertThreshold(th); err != nil {
		t.Fatalf("UpsertThreshold update: %v", err)
	}

	thresholds, err := s.ListThresholds("api-gateway")
	if err != nil {
		t.Fatalf("ListThresholds: %v", err)
	}
	if len(thresholds) != 1 {
		t.Fatalf("expected 1 threshold, got %d", len(thresholds))
	}
	if thresholds[0].Threshold != 2500.0 {
		t.Errorf("threshold value: got %v, want 2500", thresholds[0].Threshold)
	}
}
