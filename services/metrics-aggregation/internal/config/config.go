// Package config loads service configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all configuration values for the metrics aggregation service.
type Config struct {
	HTTPPort        string
	RabbitMQDSN     string
	DBPath          string
	PrefetchCount   int
	WindowDuration  time.Duration // time window for aggregations
}

// Load reads environment variables and returns a validated Config.
func Load() (*Config, error) {
	c := &Config{
		HTTPPort:       getEnv("HTTP_PORT", "8082"),
		RabbitMQDSN:    getEnv("RABBITMQ_DSN", "amqp://guest:guest@localhost:5672/"),
		DBPath:         getEnv("DB_PATH", "./data/metrics.db"),
		PrefetchCount:  10,
		WindowDuration: 1 * time.Minute,
	}

	if winStr := getEnv("WINDOW_SECONDS", ""); winStr != "" {
		secs, err := strconv.Atoi(winStr)
		if err != nil || secs <= 0 {
			return nil, fmt.Errorf("WINDOW_SECONDS must be a positive integer")
		}
		c.WindowDuration = time.Duration(secs) * time.Second
	}

	if c.HTTPPort == "" || c.DBPath == "" {
		return nil, fmt.Errorf("HTTP_PORT and DB_PATH must not be empty")
	}
	return c, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
