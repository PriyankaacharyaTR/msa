-- Migration 003: Create metrics and aggregated metrics tables

CREATE TABLE IF NOT EXISTS metrics (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    service_id  INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    service_name TEXT   NOT NULL,
    metric_name TEXT    NOT NULL,
    value       REAL    NOT NULL,
    unit        TEXT,
    labels      TEXT, -- JSON-encoded labels
    timestamp   DATETIME NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_metrics_service      ON metrics(service_id);
CREATE INDEX IF NOT EXISTS idx_metrics_name         ON metrics(metric_name);
CREATE INDEX IF NOT EXISTS idx_metrics_timestamp    ON metrics(timestamp);
CREATE INDEX IF NOT EXISTS idx_metrics_svc_name_ts  ON metrics(service_name, metric_name, timestamp);

-- Stores pre-computed aggregations for a time window
CREATE TABLE IF NOT EXISTS aggregated_metrics (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    service_name TEXT    NOT NULL,
    metric_name  TEXT    NOT NULL,
    window_start DATETIME NOT NULL,
    window_end   DATETIME NOT NULL,
    count        INTEGER  NOT NULL DEFAULT 0,
    sum          REAL     NOT NULL DEFAULT 0,
    min_val      REAL     NOT NULL,
    max_val      REAL     NOT NULL,
    avg_val      REAL     NOT NULL,
    p95          REAL     NOT NULL DEFAULT 0,
    p99          REAL     NOT NULL DEFAULT 0,
    created_at   DATETIME NOT NULL DEFAULT (datetime('now')),
    UNIQUE(service_name, metric_name, window_start, window_end)
);

CREATE INDEX IF NOT EXISTS idx_agg_metrics_svc_name  ON aggregated_metrics(service_name, metric_name);
CREATE INDEX IF NOT EXISTS idx_agg_metrics_window    ON aggregated_metrics(window_start, window_end);
