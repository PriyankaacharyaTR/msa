// Package config loads service configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds all configuration values for the anomaly detection service.
type Config struct {
	HTTPPort            string
	DBPath              string
	MetricsServiceURL   string
	LogsServiceURL      string

	// Threshold-based detection config (all configurable via env)
	HighResponseTimeMs  float64 // alert when response_time P95 > this (ms)
	ErrorRateThreshold  float64 // alert when error rate > this percentage (0–100)
	CPUThreshold        float64 // alert when cpu_utilization > this percentage (0–100)
	MemoryThreshold     float64 // alert when memory_utilization > this percentage (0–100)
	TrafficSpikeRatio   float64 // alert when request count > baseline * this ratio
	EvalIntervalSeconds int     // how often to run all detectors (seconds)

	// Deduplication window: suppress re-alerting for the same service+type for this many seconds
	DedupeWindowSeconds int
}

// Load reads environment variables and returns a validated Config.
func Load() (*Config, error) {
	c := &Config{
		HTTPPort:            getEnv("HTTP_PORT", "8083"),
		DBPath:              getEnv("DB_PATH", "./data/anomalies.db"),
		MetricsServiceURL:   getEnv("METRICS_SERVICE_URL", "http://localhost:8082"),
		LogsServiceURL:      getEnv("LOGS_SERVICE_URL", "http://localhost:8081"),
		HighResponseTimeMs:  2000.0,
		ErrorRateThreshold:  10.0,
		CPUThreshold:        90.0,
		MemoryThreshold:     90.0,
		TrafficSpikeRatio:   3.0,
		EvalIntervalSeconds: 30,
		DedupeWindowSeconds: 300, // 5 minutes
	}

	if err := parseFloat("HIGH_RESPONSE_TIME_MS", &c.HighResponseTimeMs); err != nil {
		return nil, err
	}
	if err := parseFloat("ERROR_RATE_THRESHOLD", &c.ErrorRateThreshold); err != nil {
		return nil, err
	}
	if err := parseFloat("CPU_THRESHOLD", &c.CPUThreshold); err != nil {
		return nil, err
	}
	if err := parseFloat("MEMORY_THRESHOLD", &c.MemoryThreshold); err != nil {
		return nil, err
	}
	if err := parseFloat("TRAFFIC_SPIKE_RATIO", &c.TrafficSpikeRatio); err != nil {
		return nil, err
	}
	if v := getEnv("EVAL_INTERVAL_SECONDS", ""); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("EVAL_INTERVAL_SECONDS must be a positive integer")
		}
		c.EvalIntervalSeconds = n
	}
	if v := getEnv("DEDUPE_WINDOW_SECONDS", ""); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("DEDUPE_WINDOW_SECONDS must be a positive integer")
		}
		c.DedupeWindowSeconds = n
	}
	return c, nil
}

func parseFloat(env string, dest *float64) error {
	v := getEnv(env, "")
	if v == "" {
		return nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 {
		return fmt.Errorf("%s must be a non-negative number", env)
	}
	*dest = f
	return nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
