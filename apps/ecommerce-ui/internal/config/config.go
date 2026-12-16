package config

import "os"

type Config struct {
	HTTPPort          string
	UserServiceURL    string
	ProductServiceURL string
	OrderServiceURL   string
	PaymentServiceURL string
	ObsEngineURL      string
	PrometheusURL     string
	GrafanaURL        string
	RabbitMQURL       string
	RabbitMQUser      string
	RabbitMQPassword  string
	TempoURL          string
	LokiURL           string
	OTelCollectorURL  string
	VectorURL         string
	TemplatesDir      string
	StaticDir         string
}

func Load() *Config {
	return &Config{
		HTTPPort:          getEnv("HTTP_PORT", "9005"),
		UserServiceURL:    getEnv("USER_SERVICE_URL", "http://localhost:9001"),
		ProductServiceURL: getEnv("PRODUCT_SERVICE_URL", "http://localhost:9002"),
		OrderServiceURL:   getEnv("ORDER_SERVICE_URL", "http://localhost:9003"),
		PaymentServiceURL: getEnv("PAYMENT_SERVICE_URL", "http://localhost:9004"),
		ObsEngineURL:      getEnv("OBS_ENGINE_URL", "http://localhost:8085"),
		PrometheusURL:     getEnv("PROMETHEUS_URL", "http://localhost:9090"),
		GrafanaURL:        getEnv("GRAFANA_URL", "http://localhost:3000"),
		RabbitMQURL:       getEnv("RABBITMQ_MANAGEMENT_URL", "http://localhost:15672"),
		RabbitMQUser:      getEnv("RABBITMQ_USER", "guest"),
		RabbitMQPassword:  getEnv("RABBITMQ_PASSWORD", "guest"),
		TempoURL:          getEnv("TEMPO_URL", "http://localhost:3200"),
		LokiURL:           getEnv("LOKI_URL", "http://localhost:3100"),
		OTelCollectorURL:  getEnv("OTEL_COLLECTOR_URL", "http://localhost:8888"),
		VectorURL:         getEnv("VECTOR_URL", "http://localhost:8686"),
		TemplatesDir:      getEnv("TEMPLATES_DIR", "../templates"),
		StaticDir:         getEnv("STATIC_DIR", "../static"),
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
