// Package store_test tests SQLite persistence for log entries.
package store_test

import (
	"os"
	"testing"
	"time"

	"observability/log-processing/internal/normalizer"
	"observability/log-processing/internal/store"
)

func tmpDB(t *testing.T) *store.Store {
	t.Helper()
	f, err := os.CreateTemp("", "logs-test-*.db")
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

func insertLog(t *testing.T, s *store.Store, svcName, level, msg string) {
	t.Helper()
	svcID, err := s.UpsertService(svcName)
	if err != nil {
		t.Fatalf("UpsertService: %v", err)
	}
	nl := &normalizer.NormalizedLog{
		ServiceName: svcName,
		Level:       level,
		Category:    "application",
		Message:     msg,
		Timestamp:   time.Now().UTC(),
	}
	if _, err := s.InsertLog(svcID, nl); err != nil {
		t.Fatalf("InsertLog: %v", err)
	}
}

func TestInsertAndSearchLog(t *testing.T) {
	s := tmpDB(t)
	insertLog(t, s, "auth-service", "error", "token validation failed")

	rows, total, err := s.SearchLogs(store.LogFilter{
		ServiceName: "auth-service",
		Limit:       10,
	})
	if err != nil {
		t.Fatalf("SearchLogs: %v", err)
	}
	if total != 1 {
		t.Errorf("expected 1 log, got %d", total)
	}
	if rows[0].Level != "error" {
		t.Errorf("log level: got %q, want error", rows[0].Level)
	}
}

func TestSearchLogs_FilterByLevel(t *testing.T) {
	s := tmpDB(t)
	insertLog(t, s, "svc", "info", "startup")
	insertLog(t, s, "svc", "error", "crash")
	insertLog(t, s, "svc", "warning", "disk low")

	_, total, _ := s.SearchLogs(store.LogFilter{Level: "error"})
	if total != 1 {
		t.Errorf("level=error: got %d, want 1", total)
	}
}

func TestSearchLogs_FilterBySearch(t *testing.T) {
	s := tmpDB(t)
	insertLog(t, s, "svc", "info", "user alice logged in")
	insertLog(t, s, "svc", "info", "user bob logged in")
	insertLog(t, s, "svc", "error", "payment gateway timeout")

	rows, total, _ := s.SearchLogs(store.LogFilter{Search: "alice"})
	if total != 1 {
		t.Errorf("search alice: got %d, want 1", total)
	}
	if rows[0].Message != "user alice logged in" {
		t.Errorf("unexpected message: %q", rows[0].Message)
	}
}

func TestSearchLogs_TimeRangeFilter(t *testing.T) {
	s := tmpDB(t)

	past := time.Now().UTC().Add(-2 * time.Hour)
	svcID, _ := s.UpsertService("time-svc")
	s.InsertLog(svcID, &normalizer.NormalizedLog{
		ServiceName: "time-svc", Level: "info",
		Category: "application", Message: "old message", Timestamp: past,
	})
	s.InsertLog(svcID, &normalizer.NormalizedLog{
		ServiceName: "time-svc", Level: "info",
		Category: "application", Message: "recent message",
		Timestamp: time.Now().UTC(),
	})

	// Only messages from last hour
	_, total, _ := s.SearchLogs(store.LogFilter{
		From: time.Now().UTC().Add(-1 * time.Hour),
	})
	if total != 1 {
		t.Errorf("time filter: got %d, want 1", total)
	}
}

func TestUpsertService_Idempotent(t *testing.T) {
	s := tmpDB(t)
	id1, _ := s.UpsertService("my-service")
	id2, _ := s.UpsertService("my-service")
	if id1 != id2 {
		t.Errorf("upsert should return same ID: %d vs %d", id1, id2)
	}
}

func TestPagination(t *testing.T) {
	s := tmpDB(t)
	for i := 0; i < 25; i++ {
		insertLog(t, s, "bulk-svc", "info", "log line")
	}
	rows, total, _ := s.SearchLogs(store.LogFilter{
		ServiceName: "bulk-svc",
		Limit:       10,
		Offset:      0,
	})
	if total != 25 {
		t.Errorf("total: got %d, want 25", total)
	}
	if len(rows) != 10 {
		t.Errorf("page size: got %d, want 10", len(rows))
	}
}
