// Package config loads dashboard service configuration from environment variables.
package config

import "os"

// Config holds all configuration for the dashboard service.
type Config struct {
	HTTPPort          string
	QueryAPIURL       string   // query-api base URL
	AnomalyAPIURL     string   // anomaly-detection base URL
	LogsAPIURL        string   // log-processing base URL
	MetricsAPIURL     string   // metrics-aggregation base URL
	IngestURL         string   // telemetry-ingestion base URL
	SSEIntervalSecs   int
}

// Load reads environment variables.
func Load() *Config {
	return &Config{
		HTTPPort:        getEnv("HTTP_PORT", "8085"),
		QueryAPIURL:     getEnv("QUERY_API_URL", "http://localhost:8084"),
		AnomalyAPIURL:   getEnv("ANOMALY_API_URL", "http://localhost:8083"),
		LogsAPIURL:      getEnv("LOGS_API_URL", "http://localhost:8081"),
		MetricsAPIURL:   getEnv("METRICS_API_URL", "http://localhost:8082"),
		IngestURL:       getEnv("INGEST_API_URL", "http://localhost:8080"),
		SSEIntervalSecs: 10,
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
