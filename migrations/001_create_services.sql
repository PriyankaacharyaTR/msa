-- Migration 001: Create services table
-- Tracks all services that send telemetry to the platform.

CREATE TABLE IF NOT EXISTS services (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT    NOT NULL UNIQUE,
    description TEXT,
    version     TEXT,
    status      TEXT    NOT NULL DEFAULT 'healthy'
                CHECK(status IN ('healthy', 'degraded', 'down')),
    last_seen_at DATETIME NOT NULL DEFAULT (datetime('now')),
    created_at  DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at  DATETIME NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_services_name   ON services(name);
CREATE INDEX IF NOT EXISTS idx_services_status ON services(status);
