// Package normalizer categorizes and normalizes incoming raw log events.
package normalizer

import (
	"strings"
	"time"
)

// RawLog is the log payload as received from RabbitMQ.
type RawLog struct {
	ServiceName string            `json:"service_name"`
	Level       string            `json:"level"`
	Message     string            `json:"message"`
	Timestamp   time.Time         `json:"timestamp"`
	TraceID     string            `json:"trace_id,omitempty"`
	SpanID      string            `json:"span_id,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// NormalizedLog is a fully processed log entry ready for storage.
type NormalizedLog struct {
	ServiceName string
	Level       string
	Category    string
	Message     string
	TraceID     string
	SpanID      string
	Metadata    map[string]string
	Timestamp   time.Time
}

// securityKeywords are patterns that signal a security-category log.
var securityKeywords = []string{
	"auth", "login", "logout", "password", "token", "jwt",
	"unauthorized", "forbidden", "403", "401", "hack", "breach",
	"permission", "privilege", "escalation",
}

// accessKeywords are patterns that signal an access-category log.
var accessKeywords = []string{
	"http", "request", "response", "get ", "post ", "put ", "delete ",
	"200", "201", "204", "301", "302", "400", "404", "500",
	"api", "endpoint", "route",
}

// systemKeywords are patterns that signal a system-category log.
var systemKeywords = []string{
	"cpu", "memory", "disk", "io", "file", "process", "thread",
	"goroutine", "gc ", "garbage", "heap", "startup", "shutdown",
	"connection", "socket", "network",
}

// Normalize transforms a RawLog into a NormalizedLog, filling in defaults.
func Normalize(raw *RawLog) *NormalizedLog {
	level := strings.ToLower(strings.TrimSpace(raw.Level))
	if level == "" {
		level = "info"
	}

	msg := strings.TrimSpace(raw.Message)
	ts := raw.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	return &NormalizedLog{
		ServiceName: strings.TrimSpace(raw.ServiceName),
		Level:       level,
		Category:    categorize(msg, level),
		Message:     msg,
		TraceID:     raw.TraceID,
		SpanID:      raw.SpanID,
		Metadata:    raw.Metadata,
		Timestamp:   ts,
	}
}

// categorize determines the log category from the message content and level.
func categorize(msg, level string) string {
	lower := strings.ToLower(msg)

	// Security takes highest priority
	for _, kw := range securityKeywords {
		if strings.Contains(lower, kw) {
			return "security"
		}
	}

	// Error-level logs that mention HTTP patterns are still access logs
	for _, kw := range accessKeywords {
		if strings.Contains(lower, kw) {
			return "access"
		}
	}

	// System-level patterns
	for _, kw := range systemKeywords {
		if strings.Contains(lower, kw) {
			return "system"
		}
	}

	return "application"
}
