-- Migration 004: Create traces and trace_spans tables

CREATE TABLE IF NOT EXISTS traces (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    trace_id       TEXT    NOT NULL UNIQUE,
    service_id     INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    service_name   TEXT    NOT NULL,
    operation_name TEXT    NOT NULL,
    start_time     DATETIME NOT NULL,
    end_time       DATETIME NOT NULL,
    duration_ms    INTEGER  NOT NULL DEFAULT 0,
    status         TEXT    NOT NULL DEFAULT 'ok'
                   CHECK(status IN ('ok', 'error')),
    created_at     DATETIME NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_traces_trace_id    ON traces(trace_id);
CREATE INDEX IF NOT EXISTS idx_traces_service     ON traces(service_id);
CREATE INDEX IF NOT EXISTS idx_traces_start_time  ON traces(start_time);
CREATE INDEX IF NOT EXISTS idx_traces_status      ON traces(status);
CREATE INDEX IF NOT EXISTS idx_traces_duration    ON traces(duration_ms);

CREATE TABLE IF NOT EXISTS trace_spans (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    trace_id       TEXT    NOT NULL REFERENCES traces(trace_id) ON DELETE CASCADE,
    span_id        TEXT    NOT NULL UNIQUE,
    parent_span_id TEXT,
    service_name   TEXT    NOT NULL,
    operation_name TEXT    NOT NULL,
    start_time     DATETIME NOT NULL,
    end_time       DATETIME NOT NULL,
    duration_ms    INTEGER  NOT NULL DEFAULT 0,
    status         TEXT    NOT NULL DEFAULT 'ok'
                   CHECK(status IN ('ok', 'error')),
    tags           TEXT, -- JSON-encoded tags
    created_at     DATETIME NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_spans_trace_id    ON trace_spans(trace_id);
CREATE INDEX IF NOT EXISTS idx_spans_span_id     ON trace_spans(span_id);
CREATE INDEX IF NOT EXISTS idx_spans_parent      ON trace_spans(parent_span_id);
CREATE INDEX IF NOT EXISTS idx_spans_service     ON trace_spans(service_name);
CREATE INDEX IF NOT EXISTS idx_spans_start_time  ON trace_spans(start_time);
