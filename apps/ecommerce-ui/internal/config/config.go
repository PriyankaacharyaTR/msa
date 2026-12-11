package config

import "os"

type Config struct {
	HTTPPort       string
	UserServiceURL    string
	ProductServiceURL string
	OrderServiceURL   string
	PaymentServiceURL string
	TemplatesDir   string
	StaticDir      string
}

func Load() *Config {
	return &Config{
		HTTPPort:          getEnv("HTTP_PORT", "9090"),
		UserServiceURL:    getEnv("USER_SERVICE_URL", "http://localhost:9001"),
		ProductServiceURL: getEnv("PRODUCT_SERVICE_URL", "http://localhost:9002"),
		OrderServiceURL:   getEnv("ORDER_SERVICE_URL", "http://localhost:9003"),
		PaymentServiceURL: getEnv("PAYMENT_SERVICE_URL", "http://localhost:9004"),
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
