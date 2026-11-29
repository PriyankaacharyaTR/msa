// Package store handles SQLite persistence for metrics.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	shareddb "observability/shared/db"
)

var migrations = map[string]string{
	"001_create_services.sql": `
CREATE TABLE IF NOT EXISTS services (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	name         TEXT    NOT NULL UNIQUE,
	last_seen_at DATETIME NOT NULL DEFAULT (datetime('now')),
	created_at   DATETIME NOT NULL DEFAULT (datetime('now')),
	updated_at   DATETIME NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_svc_name ON services(name);`,

	"002_create_metrics.sql": `
CREATE TABLE IF NOT EXISTS metrics (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	service_id   INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE,
	service_name TEXT    NOT NULL,
	metric_name  TEXT    NOT NULL,
	value        REAL    NOT NULL,
	unit         TEXT,
	labels       TEXT,
	timestamp    DATETIME NOT NULL,
	created_at   DATETIME NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_metrics_svc     ON metrics(service_id);
CREATE INDEX IF NOT EXISTS idx_metrics_name    ON metrics(metric_name);
CREATE INDEX IF NOT EXISTS idx_metrics_ts      ON metrics(timestamp);
CREATE INDEX IF NOT EXISTS idx_metrics_svc_nm_ts ON metrics(service_name, metric_name, timestamp);`,

	"003_create_aggregated_metrics.sql": `
CREATE TABLE IF NOT EXISTS aggregated_metrics (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	service_name TEXT    NOT NULL,
	metric_name  TEXT    NOT NULL,
	window_start DATETIME NOT NULL,
	window_end   DATETIME NOT NULL,
	count        INTEGER  NOT NULL DEFAULT 0,
	sum_val      REAL     NOT NULL DEFAULT 0,
	min_val      REAL     NOT NULL,
	max_val      REAL     NOT NULL,
	avg_val      REAL     NOT NULL,
	p95          REAL     NOT NULL DEFAULT 0,
	p99          REAL     NOT NULL DEFAULT 0,
	created_at   DATETIME NOT NULL DEFAULT (datetime('now')),
	UNIQUE(service_name, metric_name, window_start, window_end)
);
CREATE INDEX IF NOT EXISTS idx_agg_svc_name  ON aggregated_metrics(service_name, metric_name);
CREATE INDEX IF NOT EXISTS idx_agg_window    ON aggregated_metrics(window_start, window_end);`,
}

// RawMetric is a single metric data point for storage.
type RawMetric struct {
	ServiceName string
	MetricName  string
	Value       float64
	Unit        string
	Labels      map[string]string
	Timestamp   time.Time
}

// AggregatedMetric holds computed statistical aggregations over a time window.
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

// Store provides metrics persistence operations.
type Store struct {
	db *sql.DB
}

// New opens the database and runs migrations.
func New(dbPath string) (*Store, error) {
	d, err := shareddb.Connect(dbPath)
	if err != nil {
		return nil, fmt.Errorf("connect db: %w", err)
	}
	if err := shareddb.RunMigrations(d, migrations); err != nil {
		return nil, fmt.Errorf("run migrations: %w", err)
	}
	return &Store{db: d}, nil
}

// Close closes the database connection.
func (s *Store) Close() { s.db.Close() }

// UpsertService inserts or updates a service record by name.
func (s *Store) UpsertService(name string) (int64, error) {
	_, err := s.db.Exec(`
		INSERT INTO services (name, last_seen_at, updated_at)
		VALUES (?, datetime('now'), datetime('now'))
		ON CONFLICT(name) DO UPDATE SET
			last_seen_at = datetime('now'),
			updated_at   = datetime('now')
	`, name)
	if err != nil {
		return 0, fmt.Errorf("upsert service %s: %w", name, err)
	}
	var id int64
	err = s.db.QueryRow("SELECT id FROM services WHERE name = ?", name).Scan(&id)
	return id, err
}

// InsertMetric persists a raw metric data point.
func (s *Store) InsertMetric(svcID int64, m *RawMetric) (int64, error) {
	labelsJSON := "{}"
	if m.Labels != nil {
		b, _ := json.Marshal(m.Labels)
		labelsJSON = string(b)
	}
	res, err := s.db.Exec(`
		INSERT INTO metrics (service_id, service_name, metric_name, value, unit, labels, timestamp)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		svcID, m.ServiceName, m.MetricName, m.Value, m.Unit, labelsJSON, m.Timestamp,
	)
	if err != nil {
		return 0, fmt.Errorf("insert metric: %w", err)
	}
	return res.LastInsertId()
}

// GetRawValuesInWindow returns all metric values for a service/metric pair in a time window.
// Used by the aggregator to compute statistics.
func (s *Store) GetRawValuesInWindow(serviceName, metricName string, from, to time.Time) ([]float64, error) {
	rows, err := s.db.Query(`
		SELECT value FROM metrics
		WHERE service_name = ? AND metric_name = ? AND timestamp >= ? AND timestamp < ?
		ORDER BY timestamp ASC`,
		serviceName, metricName, from, to,
	)
	if err != nil {
		return nil, fmt.Errorf("query raw values: %w", err)
	}
	defer rows.Close()

	vals := []float64{}
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		vals = append(vals, v)
	}
	return vals, rows.Err()
}

// UpsertAggregation stores or updates a computed aggregation.
func (s *Store) UpsertAggregation(a *AggregatedMetric) error {
	_, err := s.db.Exec(`
		INSERT INTO aggregated_metrics
			(service_name, metric_name, window_start, window_end, count, sum_val, min_val, max_val, avg_val, p95, p99)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(service_name, metric_name, window_start, window_end) DO UPDATE SET
			count = excluded.count,
			sum_val = excluded.sum_val,
			min_val = excluded.min_val,
			max_val = excluded.max_val,
			avg_val = excluded.avg_val,
			p95     = excluded.p95,
			p99     = excluded.p99`,
		a.ServiceName, a.MetricName, a.WindowStart, a.WindowEnd,
		a.Count, a.Sum, a.Min, a.Max, a.Avg, a.P95, a.P99,
	)
	return err
}

// MetricFilter defines query parameters for metrics queries.
type MetricFilter struct {
	ServiceName string
	MetricName  string
	From        time.Time
	To          time.Time
	Limit       int
	Offset      int
}

// QueryAggregations returns aggregated metrics matching the filter.
func (s *Store) QueryAggregations(f MetricFilter) ([]AggregatedMetric, int, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}

	conditions := []string{}
	args := []interface{}{}

	if f.ServiceName != "" {
		conditions = append(conditions, "service_name = ?")
		args = append(args, f.ServiceName)
	}
	if f.MetricName != "" {
		conditions = append(conditions, "metric_name = ?")
		args = append(args, f.MetricName)
	}
	if !f.From.IsZero() {
		conditions = append(conditions, "window_start >= ?")
		args = append(args, f.From)
	}
	if !f.To.IsZero() {
		conditions = append(conditions, "window_end <= ?")
		args = append(args, f.To)
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	if err := s.db.QueryRow("SELECT COUNT(*) FROM aggregated_metrics "+where, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count aggregations: %w", err)
	}

	query := fmt.Sprintf(`
		SELECT id, service_name, metric_name, window_start, window_end,
		       count, sum_val, min_val, max_val, avg_val, p95, p99, created_at
		FROM aggregated_metrics %s
		ORDER BY window_start DESC
		LIMIT ? OFFSET ?`, where)
	args = append(args, f.Limit, f.Offset)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query aggregations: %w", err)
	}
	defer rows.Close()

	results := []AggregatedMetric{}
	for rows.Next() {
		var a AggregatedMetric
		var wsStr, weStr, caStr string
		if err := rows.Scan(&a.ID, &a.ServiceName, &a.MetricName,
			&wsStr, &weStr, &a.Count, &a.Sum, &a.Min, &a.Max, &a.Avg, &a.P95, &a.P99, &caStr); err != nil {
			return nil, 0, fmt.Errorf("scan aggregation row: %w", err)
		}
		a.WindowStart = parseTime(wsStr)
		a.WindowEnd = parseTime(weStr)
		a.CreatedAt = parseTime(caStr)
		results = append(results, a)
	}
	return results, total, rows.Err()
}

// QueryRawMetrics returns raw metric data points matching the filter.
func (s *Store) QueryRawMetrics(f MetricFilter) ([]RawMetric, int, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}

	conditions := []string{}
	args := []interface{}{}
	if f.ServiceName != "" {
		conditions = append(conditions, "service_name = ?")
		args = append(args, f.ServiceName)
	}
	if f.MetricName != "" {
		conditions = append(conditions, "metric_name = ?")
		args = append(args, f.MetricName)
	}
	if !f.From.IsZero() {
		conditions = append(conditions, "timestamp >= ?")
		args = append(args, f.From)
	}
	if !f.To.IsZero() {
		conditions = append(conditions, "timestamp <= ?")
		args = append(args, f.To)
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	s.db.QueryRow("SELECT COUNT(*) FROM metrics "+where, countArgs...).Scan(&total)

	query := fmt.Sprintf(`
		SELECT service_name, metric_name, value, COALESCE(unit,''), COALESCE(labels,'{}'), timestamp
		FROM metrics %s ORDER BY timestamp DESC LIMIT ? OFFSET ?`, where)
	args = append(args, f.Limit, f.Offset)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query raw metrics: %w", err)
	}
	defer rows.Close()

	results := []RawMetric{}
	for rows.Next() {
		var m RawMetric
		var labelsJSON, tsStr string
		if err := rows.Scan(&m.ServiceName, &m.MetricName, &m.Value, &m.Unit, &labelsJSON, &tsStr); err != nil {
			return nil, 0, err
		}
		json.Unmarshal([]byte(labelsJSON), &m.Labels)
		m.Timestamp = parseTime(tsStr)
		results = append(results, m)
	}
	return results, total, rows.Err()
}

func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z", "2006-01-02 15:04:05"} {
		t, err := time.Parse(layout, s)
		if err == nil {
			return t
		}
	}
	return time.Time{}
}
