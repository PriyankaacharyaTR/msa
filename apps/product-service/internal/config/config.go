package config

import "os"

type Config struct {
	HTTPPort        string
	OrderServiceURL string
	TelemetryURL    string
	OTLPEndpoint    string
	Environment     string
}

func Load() *Config {
	return &Config{
		HTTPPort:        getEnv("HTTP_PORT", "9002"),
		OrderServiceURL: getEnv("ORDER_SERVICE_URL", "http://localhost:9003"),
		TelemetryURL:    getEnv("TELEMETRY_INGESTION_URL", "http://localhost:8080"),
		OTLPEndpoint:    getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "otel-collector:4318"),
		Environment:     getEnv("ENVIRONMENT", "development"),
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
