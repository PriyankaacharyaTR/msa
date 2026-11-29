package config

import "os"

type Config struct {
	HTTPPort           string
	PaymentServiceURL  string
	ProductServiceURL  string
	TelemetryURL       string
	OTLPEndpoint       string
	Environment        string
	SimulateSlowDB     bool
	SimulateHTTP500    bool
}

func Load() *Config {
	return &Config{
		HTTPPort:          getEnv("HTTP_PORT", "9003"),
		PaymentServiceURL: getEnv("PAYMENT_SERVICE_URL", "http://localhost:9004"),
		ProductServiceURL: getEnv("PRODUCT_SERVICE_URL", "http://localhost:9002"),
		TelemetryURL:      getEnv("TELEMETRY_INGESTION_URL", "http://localhost:8080"),
		OTLPEndpoint:      getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "otel-collector:4318"),
		Environment:       getEnv("ENVIRONMENT", "development"),
		SimulateSlowDB:    getEnv("SIMULATE_SLOW_DB", "") == "true",
		SimulateHTTP500:   getEnv("SIMULATE_HTTP_500", "") == "true",
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
