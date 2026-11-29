// Package config loads service configuration from environment variables.
package config

import (
	"fmt"
	"os"
)

// Config holds all configuration values for the log processing service.
type Config struct {
	HTTPPort      string
	RabbitMQDSN   string
	DBPath        string
	MaxRetries    int
	PrefetchCount int
}

// Load reads environment variables and returns a validated Config.
func Load() (*Config, error) {
	c := &Config{
		HTTPPort:      getEnv("HTTP_PORT", "8081"),
		RabbitMQDSN:   getEnv("RABBITMQ_DSN", "amqp://guest:guest@localhost:5672/"),
		DBPath:        getEnv("DB_PATH", "./data/logs.db"),
		PrefetchCount: 10,
		MaxRetries:    3,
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
