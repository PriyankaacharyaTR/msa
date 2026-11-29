package normalizer_test

import (
	"testing"
	"time"

	"observability/log-processing/internal/normalizer"
)

func TestNormalize_SetsDefaults(t *testing.T) {
	raw := &normalizer.RawLog{
		ServiceName: "  my-svc  ",
		Level:       "INFO",
		Message:     "startup complete",
	}
	n := normalizer.Normalize(raw)
	if n.ServiceName != "my-svc" {
		t.Errorf("expected trimmed service name, got %q", n.ServiceName)
	}
	if n.Level != "info" {
		t.Errorf("expected lowercase level, got %q", n.Level)
	}
	if n.Timestamp.IsZero() {
		t.Error("expected timestamp to be set")
	}
}

func TestNormalize_FallbackLevel(t *testing.T) {
	raw := &normalizer.RawLog{ServiceName: "svc", Level: "", Message: "msg"}
	n := normalizer.Normalize(raw)
	if n.Level != "info" {
		t.Errorf("expected default level 'info', got %q", n.Level)
	}
}

func TestNormalize_CategorySecurity(t *testing.T) {
	raw := &normalizer.RawLog{
		ServiceName: "svc",
		Level:       "warning",
		Message:     "failed login attempt: invalid token",
		Timestamp:   time.Now(),
	}
	n := normalizer.Normalize(raw)
	if n.Category != "security" {
		t.Errorf("expected category 'security', got %q", n.Category)
	}
}

func TestNormalize_CategoryAccess(t *testing.T) {
	raw := &normalizer.RawLog{
		ServiceName: "svc",
		Level:       "info",
		Message:     "GET /api/v1/products HTTP/1.1 200",
		Timestamp:   time.Now(),
	}
	n := normalizer.Normalize(raw)
	if n.Category != "access" {
		t.Errorf("expected category 'access', got %q", n.Category)
	}
}

func TestNormalize_CategorySystem(t *testing.T) {
	raw := &normalizer.RawLog{
		ServiceName: "svc",
		Level:       "info",
		Message:     "goroutine count: 42, heap: 12MB",
		Timestamp:   time.Now(),
	}
	n := normalizer.Normalize(raw)
	if n.Category != "system" {
		t.Errorf("expected category 'system', got %q", n.Category)
	}
}

func TestNormalize_CategoryApplication(t *testing.T) {
	raw := &normalizer.RawLog{
		ServiceName: "svc",
		Level:       "info",
		Message:     "order placed successfully",
		Timestamp:   time.Now(),
	}
	n := normalizer.Normalize(raw)
	if n.Category != "application" {
		t.Errorf("expected category 'application', got %q", n.Category)
	}
}
