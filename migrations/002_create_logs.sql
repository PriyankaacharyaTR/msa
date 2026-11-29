-- Migration 002: Create logs table
-- Stores normalized and categorized log entries.

CREATE TABLE IF NOT EXISTS logs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    service_id  INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    service_name TEXT   NOT NULL,
    level       TEXT    NOT NULL
                CHECK(level IN ('debug', 'info', 'warning', 'error', 'fatal')),
    category    TEXT    NOT NULL
                CHECK(category IN ('application', 'system', 'access', 'security')),
    message     TEXT    NOT NULL,
    trace_id    TEXT,
    span_id     TEXT,
    metadata    TEXT, -- JSON-encoded metadata
    timestamp   DATETIME NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_logs_service      ON logs(service_id);
CREATE INDEX IF NOT EXISTS idx_logs_level        ON logs(level);
CREATE INDEX IF NOT EXISTS idx_logs_category     ON logs(category);
CREATE INDEX IF NOT EXISTS idx_logs_timestamp    ON logs(timestamp);
CREATE INDEX IF NOT EXISTS idx_logs_service_ts   ON logs(service_id, timestamp);
CREATE INDEX IF NOT EXISTS idx_logs_trace_id     ON logs(trace_id);
CREATE INDEX IF NOT EXISTS idx_logs_message      ON logs(message);

-- Full-text search index for fast text matching (SQLite FTS5)
CREATE VIRTUAL TABLE IF NOT EXISTS logs_fts USING fts5(
    message,
    content='logs',
    content_rowid='id'
);

-- Triggers to keep FTS table in sync
CREATE TRIGGER IF NOT EXISTS logs_ai AFTER INSERT ON logs BEGIN
    INSERT INTO logs_fts(rowid, message) VALUES (new.id, new.message);
END;

CREATE TRIGGER IF NOT EXISTS logs_ad AFTER DELETE ON logs BEGIN
    INSERT INTO logs_fts(logs_fts, rowid, message) VALUES ('delete', old.id, old.message);
END;
