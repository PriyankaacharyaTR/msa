-- Migration 005: Create anomalies and alerts tables

CREATE TABLE IF NOT EXISTS anomalies (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    service_name TEXT     NOT NULL,
    type         TEXT     NOT NULL
                 CHECK(type IN ('high_response_time', 'error_rate', 'threshold')),
    severity     TEXT     NOT NULL
                 CHECK(severity IN ('low', 'medium', 'high', 'critical')),
    description  TEXT     NOT NULL,
    metric_name  TEXT,
    value        REAL     NOT NULL DEFAULT 0,
    threshold    REAL     NOT NULL DEFAULT 0,
    detected_at  DATETIME NOT NULL,
    resolved_at  DATETIME,
    created_at   DATETIME NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_anomalies_service     ON anomalies(service_name);
CREATE INDEX IF NOT EXISTS idx_anomalies_type       ON anomalies(type);
CREATE INDEX IF NOT EXISTS idx_anomalies_severity   ON anomalies(severity);
CREATE INDEX IF NOT EXISTS idx_anomalies_detected_at ON anomalies(detected_at);
CREATE INDEX IF NOT EXISTS idx_anomalies_active      ON anomalies(service_name, resolved_at);

CREATE TABLE IF NOT EXISTS alerts (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    anomaly_id   INTEGER NOT NULL REFERENCES anomalies(id) ON DELETE CASCADE,
    service_name TEXT    NOT NULL,
    title        TEXT    NOT NULL,
    message      TEXT    NOT NULL,
    severity     TEXT    NOT NULL
                 CHECK(severity IN ('low', 'medium', 'high', 'critical')),
    status       TEXT    NOT NULL DEFAULT 'open'
                 CHECK(status IN ('open', 'acknowledged', 'resolved')),
    created_at   DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at   DATETIME NOT NULL DEFAULT (datetime('now')),
    resolved_at  DATETIME
);

CREATE INDEX IF NOT EXISTS idx_alerts_service     ON alerts(service_name);
CREATE INDEX IF NOT EXISTS idx_alerts_status      ON alerts(status);
CREATE INDEX IF NOT EXISTS idx_alerts_severity   ON alerts(severity);
CREATE INDEX IF NOT EXISTS idx_alerts_anomaly_id ON alerts(anomaly_id);
CREATE INDEX IF NOT EXISTS idx_alerts_created_at ON alerts(created_at);
