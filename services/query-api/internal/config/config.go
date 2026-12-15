// Package config loads service configuration from environment variables.
package config

import (
	"fmt"
	"os"
)

// Config holds all configuration values for the query & dashboard API service.
type Config struct {
	HTTPPort              string
	LogsServiceURL        string
	MetricsServiceURL     string
	AnomalyServiceURL     string
	TelemetryIngestionURL string
}

// Load reads environment variables and returns a validated Config.
func Load() (*Config, error) {
	c := &Config{
		HTTPPort:              getEnv("HTTP_PORT", "8084"),
		LogsServiceURL:        getEnv("LOGS_SERVICE_URL", "http://localhost:8081"),
		MetricsServiceURL:     getEnv("METRICS_SERVICE_URL", "http://localhost:8082"),
		AnomalyServiceURL:     getEnv("ANOMALY_SERVICE_URL", "http://localhost:8083"),
		TelemetryIngestionURL: getEnv("TELEMETRY_INGESTION_URL", "http://localhost:8080"),
	}
	if c.HTTPPort == "" {
		return nil, fmt.Errorf("HTTP_PORT must not be empty")
	}
	return c, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
