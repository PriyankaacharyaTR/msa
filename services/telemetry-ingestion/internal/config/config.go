// Package config loads service configuration from environment variables.
package config

import (
	"fmt"
	"os"
)

// Config holds all configuration values for the telemetry ingestion service.
type Config struct {
	HTTPPort    string
	RabbitMQDSN string
	LogLevel    string
}

// Load reads environment variables and returns a validated Config.
func Load() (*Config, error) {
	c := &Config{
		HTTPPort:    getEnv("HTTP_PORT", "8080"),
		RabbitMQDSN: getEnv("RABBITMQ_DSN", "amqp://guest:guest@localhost:5672/"),
		LogLevel:    getEnv("LOG_LEVEL", "info"),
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
