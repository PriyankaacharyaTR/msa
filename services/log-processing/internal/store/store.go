// Package store handles SQLite persistence for log entries.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"observability/log-processing/internal/normalizer"
	shareddb "observability/shared/db"
)

// migrations are the SQL scripts needed for the log-processing database.
var migrations = map[string]string{
	"001_create_services.sql": `
CREATE TABLE IF NOT EXISTS services (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	name         TEXT    NOT NULL UNIQUE,
	description  TEXT,
	version      TEXT,
	status       TEXT    NOT NULL DEFAULT 'healthy',
	last_seen_at DATETIME NOT NULL DEFAULT (datetime('now')),
	created_at   DATETIME NOT NULL DEFAULT (datetime('now')),
	updated_at   DATETIME NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_services_name ON services(name);`,

	"002_create_logs.sql": `
CREATE TABLE IF NOT EXISTS logs (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	service_id   INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE,
	service_name TEXT    NOT NULL,
	level        TEXT    NOT NULL,
	category     TEXT    NOT NULL,
	message      TEXT    NOT NULL,
	trace_id     TEXT,
	span_id      TEXT,
	metadata     TEXT,
	timestamp    DATETIME NOT NULL,
	created_at   DATETIME NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_logs_service   ON logs(service_id);
CREATE INDEX IF NOT EXISTS idx_logs_level     ON logs(level);
CREATE INDEX IF NOT EXISTS idx_logs_category  ON logs(category);
CREATE INDEX IF NOT EXISTS idx_logs_timestamp ON logs(timestamp);
CREATE INDEX IF NOT EXISTS idx_logs_trace_id  ON logs(trace_id);`,
}

// Store provides log persistence operations.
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

// Close closes the underlying database connection.
func (s *Store) Close() { s.db.Close() }

// UpsertService inserts or updates a service record by name, returning its ID.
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

// InsertLog persists a normalized log entry and returns its assigned ID.
func (s *Store) InsertLog(svcID int64, nl *normalizer.NormalizedLog) (int64, error) {
	metaJSON := "{}"
	if nl.Metadata != nil {
		b, _ := json.Marshal(nl.Metadata)
		metaJSON = string(b)
	}

	res, err := s.db.Exec(`
		INSERT INTO logs (service_id, service_name, level, category, message, trace_id, span_id, metadata, timestamp)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		svcID, nl.ServiceName, nl.Level, nl.Category,
		nl.Message, nl.TraceID, nl.SpanID, metaJSON, nl.Timestamp,
	)
	if err != nil {
		return 0, fmt.Errorf("insert log: %w", err)
	}
	return res.LastInsertId()
}

// LogFilter defines query parameters for searching logs.
type LogFilter struct {
	ServiceName string
	Level       string
	Category    string
	Search      string    // substring search on message
	TraceID     string
	From        time.Time
	To          time.Time
	Limit       int
	Offset      int
}

// LogRow represents a single log row returned from a search.
type LogRow struct {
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

// SearchLogs queries the logs table with optional filters.
func (s *Store) SearchLogs(f LogFilter) ([]LogRow, int, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}

	conditions := []string{}
	args := []interface{}{}

	if f.ServiceName != "" {
		conditions = append(conditions, "service_name = ?")
		args = append(args, f.ServiceName)
	}
	if f.Level != "" {
		conditions = append(conditions, "level = ?")
		args = append(args, f.Level)
	}
	if f.Category != "" {
		conditions = append(conditions, "category = ?")
		args = append(args, f.Category)
	}
	if f.TraceID != "" {
		conditions = append(conditions, "trace_id = ?")
		args = append(args, f.TraceID)
	}
	if f.Search != "" {
		conditions = append(conditions, "message LIKE ?")
		args = append(args, "%"+f.Search+"%")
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

	// Count total matching rows
	var total int
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	if err := s.db.QueryRow("SELECT COUNT(*) FROM logs "+where, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count logs: %w", err)
	}

	// Paginated results
	query := fmt.Sprintf(`
		SELECT id, service_name, level, category, message,
		       COALESCE(trace_id,''), COALESCE(span_id,''), COALESCE(metadata,'{}'), timestamp
		FROM logs %s
		ORDER BY timestamp DESC
		LIMIT ? OFFSET ?`, where)
	args = append(args, f.Limit, f.Offset)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("search logs: %w", err)
	}
	defer rows.Close()

	results := []LogRow{}
	for rows.Next() {
		var r LogRow
		var metaJSON string
		var ts string
		if err := rows.Scan(&r.ID, &r.ServiceName, &r.Level, &r.Category,
			&r.Message, &r.TraceID, &r.SpanID, &metaJSON, &ts); err != nil {
			return nil, 0, fmt.Errorf("scan log row: %w", err)
		}
		json.Unmarshal([]byte(metaJSON), &r.Metadata)
		r.Timestamp, _ = time.Parse("2006-01-02T15:04:05Z", ts)
		if r.Timestamp.IsZero() {
			r.Timestamp, _ = time.Parse("2006-01-02 15:04:05", ts)
		}
		results = append(results, r)
	}
	return results, total, rows.Err()
}
