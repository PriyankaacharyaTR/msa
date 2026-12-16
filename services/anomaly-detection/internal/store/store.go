// Package store handles SQLite persistence for anomalies and alerts.
package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	shareddb "observability/shared/db"
)

var migrations = map[string]string{
	"001_create_anomalies.sql": `
CREATE TABLE IF NOT EXISTS anomalies (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	service_name TEXT     NOT NULL,
	type         TEXT     NOT NULL,
	severity     TEXT     NOT NULL,
	description  TEXT     NOT NULL,
	metric_name  TEXT,
	value        REAL     NOT NULL DEFAULT 0,
	threshold    REAL     NOT NULL DEFAULT 0,
	detected_at  DATETIME NOT NULL,
	resolved_at  DATETIME,
	created_at   DATETIME NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_anomalies_svc       ON anomalies(service_name);
CREATE INDEX IF NOT EXISTS idx_anomalies_type      ON anomalies(type);
CREATE INDEX IF NOT EXISTS idx_anomalies_severity  ON anomalies(severity);
CREATE INDEX IF NOT EXISTS idx_anomalies_detected  ON anomalies(detected_at);
CREATE INDEX IF NOT EXISTS idx_anomalies_active    ON anomalies(service_name, type, resolved_at);`,

	"002_create_alerts.sql": `
CREATE TABLE IF NOT EXISTS alerts (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	anomaly_id   INTEGER NOT NULL REFERENCES anomalies(id) ON DELETE CASCADE,
	service_name TEXT    NOT NULL,
	title        TEXT    NOT NULL,
	message      TEXT    NOT NULL,
	severity     TEXT    NOT NULL,
	status       TEXT    NOT NULL DEFAULT 'open',
	created_at   DATETIME NOT NULL DEFAULT (datetime('now')),
	updated_at   DATETIME NOT NULL DEFAULT (datetime('now')),
	resolved_at  DATETIME
);
CREATE INDEX IF NOT EXISTS idx_alerts_svc       ON alerts(service_name);
CREATE INDEX IF NOT EXISTS idx_alerts_status    ON alerts(status);
CREATE INDEX IF NOT EXISTS idx_alerts_severity  ON alerts(severity);
CREATE INDEX IF NOT EXISTS idx_alerts_anomaly   ON alerts(anomaly_id);
CREATE INDEX IF NOT EXISTS idx_alerts_created   ON alerts(created_at);`,

	"003_create_thresholds.sql": `
CREATE TABLE IF NOT EXISTS thresholds (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	service_name TEXT    NOT NULL,
	rule_type    TEXT    NOT NULL,
	threshold    REAL    NOT NULL,
	enabled      INTEGER NOT NULL DEFAULT 1,
	updated_at   DATETIME NOT NULL DEFAULT (datetime('now')),
	UNIQUE(service_name, rule_type)
);
CREATE INDEX IF NOT EXISTS idx_thresholds_svc ON thresholds(service_name);`,
}

// Anomaly is a detected anomaly event.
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
	CreatedAt   time.Time  `json:"created_at"`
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

// Threshold represents a configurable detection rule threshold.
type Threshold struct {
	ID          int64     `json:"id"`
	ServiceName string    `json:"service_name"`
	RuleType    string    `json:"rule_type"`
	Threshold   float64   `json:"threshold"`
	Enabled     bool      `json:"enabled"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Store provides anomaly and alert persistence.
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

// InsertAnomaly stores a new anomaly and returns its ID.
func (s *Store) InsertAnomaly(a *Anomaly) (int64, error) {
	res, err := s.db.Exec(`
		INSERT INTO anomalies (service_name, type, severity, description, metric_name, value, threshold, detected_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ServiceName, a.Type, a.Severity, a.Description,
		a.MetricName, a.Value, a.Threshold, a.DetectedAt,
	)
	if err != nil {
		return 0, fmt.Errorf("insert anomaly: %w", err)
	}
	return res.LastInsertId()
}

// InsertAlert stores an alert associated with an anomaly.
func (s *Store) InsertAlert(anomalyID int64, al *Alert) (int64, error) {
	res, err := s.db.Exec(`
		INSERT INTO alerts (anomaly_id, service_name, title, message, severity, status)
		VALUES (?, ?, ?, ?, ?, 'open')`,
		anomalyID, al.ServiceName, al.Title, al.Message, al.Severity,
	)
	if err != nil {
		return 0, fmt.Errorf("insert alert: %w", err)
	}
	return res.LastInsertId()
}

// UpdateAlertStatus updates the status of an existing alert.
func (s *Store) UpdateAlertStatus(alertID int64, status string) error {
	var resolved interface{}
	if status == "resolved" {
		resolved = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.Exec(`
		UPDATE alerts SET status = ?, updated_at = datetime('now'), resolved_at = ?
		WHERE id = ?`, status, resolved, alertID)
	return err
}

// ResolveServiceConditions closes unresolved anomalies of the given type for
// a service and resolves their non-resolved alerts. It returns the number of
// alerts that transitioned to resolved.
func (s *Store) ResolveServiceConditions(serviceName, anomalyType string) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.Exec(`
		UPDATE anomalies SET resolved_at = ?
		WHERE service_name = ? AND type = ? AND resolved_at IS NULL`,
		now, serviceName, anomalyType); err != nil {
		return 0, fmt.Errorf("resolve anomalies for %s: %w", serviceName, err)
	}
	res, err := s.db.Exec(`
		UPDATE alerts SET status = 'resolved', updated_at = datetime('now'), resolved_at = ?
		WHERE status IN ('open','acknowledged')
		  AND anomaly_id IN (SELECT id FROM anomalies WHERE service_name = ? AND type = ?)`,
		now, serviceName, anomalyType)
	if err != nil {
		return 0, fmt.Errorf("resolve alerts for %s: %w", serviceName, err)
	}
	return res.RowsAffected()
}

// AnomalyStats returns a summary count grouped by severity for open anomalies.
func (s *Store) AnomalyStats() (map[string]int, error) {
	rows, err := s.db.Query(`
		SELECT severity, COUNT(*) FROM anomalies
		WHERE resolved_at IS NULL
		GROUP BY severity`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var sev string
		var cnt int
		if err := rows.Scan(&sev, &cnt); err != nil {
			return nil, err
		}
		out[sev] = cnt
	}
	return out, rows.Err()
}

// AlertSummary returns counts of open/acknowledged/resolved alerts.
func (s *Store) AlertSummary() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM alerts GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{"open": 0, "acknowledged": 0, "resolved": 0}
	for rows.Next() {
		var status string
		var cnt int
		if err := rows.Scan(&status, &cnt); err != nil {
			return nil, err
		}
		out[status] = cnt
	}
	return out, rows.Err()
}

// UpsertThreshold inserts or updates a detection threshold.
func (s *Store) UpsertThreshold(t *Threshold) error {
	enabled := 1
	if !t.Enabled {
		enabled = 0
	}
	_, err := s.db.Exec(`
		INSERT INTO thresholds (service_name, rule_type, threshold, enabled, updated_at)
		VALUES (?, ?, ?, ?, datetime('now'))
		ON CONFLICT(service_name, rule_type) DO UPDATE SET
			threshold  = excluded.threshold,
			enabled    = excluded.enabled,
			updated_at = datetime('now')`,
		t.ServiceName, t.RuleType, t.Threshold, enabled,
	)
	return err
}

// ListThresholds returns all configured thresholds, optionally filtered by service.
func (s *Store) ListThresholds(serviceName string) ([]Threshold, error) {
	q := "SELECT id, service_name, rule_type, threshold, enabled, updated_at FROM thresholds"
	args := []interface{}{}
	if serviceName != "" {
		q += " WHERE service_name = ?"
		args = append(args, serviceName)
	}
	q += " ORDER BY service_name, rule_type"
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Threshold{}
	for rows.Next() {
		var t Threshold
		var enabledInt int
		var updStr string
		if err := rows.Scan(&t.ID, &t.ServiceName, &t.RuleType, &t.Threshold, &enabledInt, &updStr); err != nil {
			return nil, err
		}
		t.Enabled = enabledInt == 1
		t.UpdatedAt = parseTime(updStr)
		out = append(out, t)
	}
	return out, rows.Err()
}

// ---- Filters and query methods -----------------------------------------------

// AnomalyFilter defines query parameters for listing anomalies.
type AnomalyFilter struct {
	ServiceName string
	Type        string
	Severity    string
	From        time.Time
	To          time.Time
	Resolved    *bool
	Limit       int
	Offset      int
}

// QueryAnomalies lists anomalies matching the filter.
func (s *Store) QueryAnomalies(f AnomalyFilter) ([]Anomaly, int, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	conditions, args := buildAnomalyConditions(f)
	where := whereClause(conditions)

	var total int
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	s.db.QueryRow("SELECT COUNT(*) FROM anomalies "+where, countArgs...).Scan(&total)

	query := fmt.Sprintf(`
		SELECT id, service_name, type, severity, description,
		       COALESCE(metric_name,''), value, threshold, detected_at,
		       resolved_at, created_at
		FROM anomalies %s ORDER BY detected_at DESC LIMIT ? OFFSET ?`, where)
	args = append(args, f.Limit, f.Offset)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query anomalies: %w", err)
	}
	defer rows.Close()

	results := []Anomaly{}
	for rows.Next() {
		var a Anomaly
		var resolvedStr sql.NullString
		var detectedStr, createdStr string
		if err := rows.Scan(&a.ID, &a.ServiceName, &a.Type, &a.Severity,
			&a.Description, &a.MetricName, &a.Value, &a.Threshold,
			&detectedStr, &resolvedStr, &createdStr); err != nil {
			return nil, 0, fmt.Errorf("scan anomaly: %w", err)
		}
		a.DetectedAt = parseTime(detectedStr)
		a.CreatedAt = parseTime(createdStr)
		if resolvedStr.Valid && resolvedStr.String != "" {
			t := parseTime(resolvedStr.String)
			a.ResolvedAt = &t
		}
		results = append(results, a)
	}
	return results, total, rows.Err()
}

// AlertFilter defines query parameters for listing alerts.
type AlertFilter struct {
	ServiceName string
	Status      string
	Severity    string
	From        time.Time
	To          time.Time
	Limit       int
	Offset      int
}

// QueryAlerts lists alerts matching the filter.
func (s *Store) QueryAlerts(f AlertFilter) ([]Alert, int, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	conditions, args := buildAlertConditions(f)
	where := whereClause(conditions)

	var total int
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	s.db.QueryRow("SELECT COUNT(*) FROM alerts "+where, countArgs...).Scan(&total)

	query := fmt.Sprintf(`
		SELECT id, anomaly_id, service_name, title, message, severity, status,
		       created_at, updated_at, resolved_at
		FROM alerts %s ORDER BY created_at DESC LIMIT ? OFFSET ?`, where)
	args = append(args, f.Limit, f.Offset)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query alerts: %w", err)
	}
	defer rows.Close()

	results := []Alert{}
	for rows.Next() {
		var a Alert
		var resolvedStr sql.NullString
		var caStr, uaStr string
		if err := rows.Scan(&a.ID, &a.AnomalyID, &a.ServiceName, &a.Title,
			&a.Message, &a.Severity, &a.Status, &caStr, &uaStr, &resolvedStr); err != nil {
			return nil, 0, fmt.Errorf("scan alert: %w", err)
		}
		a.CreatedAt = parseTime(caStr)
		a.UpdatedAt = parseTime(uaStr)
		if resolvedStr.Valid && resolvedStr.String != "" {
			t := parseTime(resolvedStr.String)
			a.ResolvedAt = &t
		}
		results = append(results, a)
	}
	return results, total, rows.Err()
}

// ---- Helpers -----------------------------------------------------------------

func buildAnomalyConditions(f AnomalyFilter) ([]string, []interface{}) {
	c, a := []string{}, []interface{}{}
	if f.ServiceName != "" {
		c, a = append(c, "service_name = ?"), append(a, f.ServiceName)
	}
	if f.Type != "" {
		c, a = append(c, "type = ?"), append(a, f.Type)
	}
	if f.Severity != "" {
		c, a = append(c, "severity = ?"), append(a, f.Severity)
	}
	if !f.From.IsZero() {
		c, a = append(c, "detected_at >= ?"), append(a, f.From)
	}
	if !f.To.IsZero() {
		c, a = append(c, "detected_at <= ?"), append(a, f.To)
	}
	if f.Resolved != nil {
		if *f.Resolved {
			c = append(c, "resolved_at IS NOT NULL")
		} else {
			c = append(c, "resolved_at IS NULL")
		}
	}
	return c, a
}

func buildAlertConditions(f AlertFilter) ([]string, []interface{}) {
	c, a := []string{}, []interface{}{}
	if f.ServiceName != "" {
		c, a = append(c, "service_name = ?"), append(a, f.ServiceName)
	}
	if f.Status != "" {
		c, a = append(c, "status = ?"), append(a, f.Status)
	}
	if f.Severity != "" {
		c, a = append(c, "severity = ?"), append(a, f.Severity)
	}
	if !f.From.IsZero() {
		c, a = append(c, "created_at >= ?"), append(a, f.From)
	}
	if !f.To.IsZero() {
		c, a = append(c, "created_at <= ?"), append(a, f.To)
	}
	return c, a
}

func whereClause(conditions []string) string {
	if len(conditions) == 0 {
		return ""
	}
	return "WHERE " + strings.Join(conditions, " AND ")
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
