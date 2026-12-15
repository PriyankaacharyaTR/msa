// Package config loads user-service configuration from environment variables.
package config

import "os"

// Config holds all configuration for the user service.
type Config struct {
	HTTPPort          string
	ProductServiceURL string
	TelemetryURL      string
	OTLPEndpoint      string
	Environment       string
}

// Load reads environment variables.
func Load() *Config {
	return &Config{
		HTTPPort:          getEnv("HTTP_PORT", "9001"),
		ProductServiceURL: getEnv("PRODUCT_SERVICE_URL", "http://localhost:9002"),
		TelemetryURL:      getEnv("TELEMETRY_INGESTION_URL", "http://localhost:8080"),
		OTLPEndpoint:      getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "otel-collector:4318"),
		Environment:       getEnv("ENVIRONMENT", "development"),
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
