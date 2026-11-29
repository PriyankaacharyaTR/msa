// Package db provides SQLite connection and migration helpers.
package db

import (
	"database/sql"
	"fmt"
	"log"
	"sort"

	_ "modernc.org/sqlite" // registers the "sqlite" driver with database/sql
)

// Connect opens (and creates if needed) a SQLite database with WAL mode enabled.
func Connect(path string) (*sql.DB, error) {
	dsn := fmt.Sprintf("file:%s?_journal_mode=WAL&_busy_timeout=5000&_synchronous=NORMAL&_foreign_keys=ON", path)
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	// SQLite is single-writer; keep connection pool at 1 to avoid SQLITE_BUSY.
	d.SetMaxOpenConns(1)
	if err := d.Ping(); err != nil {
		return nil, fmt.Errorf("ping sqlite %s: %w", path, err)
	}
	return d, nil
}

// RunMigrations applies pending migrations from the given map.
// Each key is a migration filename and each value is the SQL content.
// Migrations run in sorted filename order inside a transaction.
func RunMigrations(d *sql.DB, migrations map[string]string) error {
	// Create migrations tracking table if not present
	if _, err := d.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		name       TEXT PRIMARY KEY,
		applied_at DATETIME NOT NULL DEFAULT (datetime('now'))
	)`); err != nil {
		return fmt.Errorf("create schema_migrations table: %w", err)
	}

	// Collect already-applied migrations
	rows, err := d.Query("SELECT name FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("query applied migrations: %w", err)
	}
	applied := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return fmt.Errorf("scan migration name: %w", err)
		}
		applied[name] = true
	}
	rows.Close()

	// Collect and sort pending migrations
	pending := make([]string, 0, len(migrations))
	for name := range migrations {
		if !applied[name] {
			pending = append(pending, name)
		}
	}
	sort.Strings(pending)

	for _, name := range pending {
		sqlContent := migrations[name]
		tx, err := d.Begin()
		if err != nil {
			return fmt.Errorf("begin tx for %s: %w", name, err)
		}
		if _, err := tx.Exec(sqlContent); err != nil {
			tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := tx.Exec("INSERT INTO schema_migrations (name) VALUES (?)", name); err != nil {
			tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
		log.Printf("[db] applied migration: %s", name)
	}
	return nil
}
