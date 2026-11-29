package config

import (
	"os"
	"strconv"
)

// Config holds all configuration for the payment service.
type Config struct {
	HTTPPort    string
	TelemetryURL string
	OTLPEndpoint string
	Environment  string

	// Failure simulation configuration
	SimulatePaymentFailureRate float64 // 0.0–1.0: fraction of payments to fail
	SimulateSlowDB             bool
	SimulateTimeout            bool    // simulate a service timeout on payment
	SimulateHighTraffic        bool    // log bursts to simulate high load
}

// Load reads environment variables.
func Load() *Config {
	c := &Config{
		HTTPPort:                   getEnv("HTTP_PORT", "9004"),
		TelemetryURL:               getEnv("TELEMETRY_INGESTION_URL", "http://localhost:8080"),
		OTLPEndpoint:               getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "otel-collector:4318"),
		Environment:                getEnv("ENVIRONMENT", "development"),
		SimulateSlowDB:             getEnv("SIMULATE_SLOW_DB", "") == "true",
		SimulateTimeout:            getEnv("SIMULATE_TIMEOUT", "") == "true",
		SimulateHighTraffic:        getEnv("SIMULATE_HIGH_TRAFFIC", "") == "true",
		SimulatePaymentFailureRate: 0.0,
	}
	if v := getEnv("SIMULATE_PAYMENT_FAILURE_RATE", ""); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err == nil && f >= 0 && f <= 1 {
			c.SimulatePaymentFailureRate = f
		}
	}
	return c
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
