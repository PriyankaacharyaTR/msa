package main

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"observability/ecommerce-ui/internal/config"
	"observability/ecommerce-ui/internal/handler"
	"observability/ecommerce-ui/internal/proxy"
)

func main() {
	cfg := config.Load()
	log.Printf("[ecommerce-ui] starting on port %s", cfg.HTTPPort)

	templates, err := loadTemplates(cfg.TemplatesDir)
	if err != nil {
		log.Fatalf("[ecommerce-ui] templates: %v", err)
	}

	client := proxy.New(cfg.UserServiceURL, cfg.ProductServiceURL, cfg.OrderServiceURL, cfg.PaymentServiceURL,
		proxy.ComponentEndpoints{
			Dashboard:     cfg.ObsEngineURL,
			Prometheus:    cfg.PrometheusURL,
			Grafana:       cfg.GrafanaURL,
			RabbitMQ:      cfg.RabbitMQURL,
			RabbitMQUser:  cfg.RabbitMQUser,
			RabbitMQPass:  cfg.RabbitMQPassword,
			Tempo:         cfg.TempoURL,
			Loki:          cfg.LokiURL,
			OTelCollector: cfg.OTelCollectorURL,
			Vector:        cfg.VectorURL,
		})
	h := handler.New(client, templates)

	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(cfg.StaticDir))))
	mux.HandleFunc("/", h.Index)
	for _, route := range []string{"/shop", "/search", "/product/", "/wishlist", "/cart", "/checkout", "/confirmation"} {
		mux.HandleFunc(route, h.Shop)
	}
	mux.HandleFunc("/orders", h.Orders)
	mux.HandleFunc("/users", h.Users)
	mux.HandleFunc("/simulate", h.Simulate)
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/api/order", h.APIPlaceOrder)
	mux.HandleFunc("/api/users", h.APICreateUser)
	mux.HandleFunc("/api/simulate", h.APISimulate)
	mux.HandleFunc("/api/components", h.APIComponents)
	mux.HandleFunc("/api/products", h.APIProducts)
	mux.HandleFunc("/api/orders", h.APIOrders)

	srv := &http.Server{
		Addr:         ":" + cfg.HTTPPort,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	log.Printf("[ecommerce-ui] open http://localhost:%s", cfg.HTTPPort)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func loadTemplates(dir string) (map[string]*template.Template, error) {
	layoutPath := filepath.Join(dir, "layout.html")
	layoutBytes, err := os.ReadFile(layoutPath)
	if err != nil {
		return nil, fmt.Errorf("read layout: %w", err)
	}

	pages := []string{"shop.html", "orders.html", "users.html", "simulate.html"}
	templates := make(map[string]*template.Template, len(pages))
	for _, page := range pages {
		pagePath := filepath.Join(dir, page)
		pageBytes, err := os.ReadFile(pagePath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", page, err)
		}
		t, err := template.New("layout").Parse(string(layoutBytes))
		if err != nil {
			return nil, err
		}
		if _, err = t.Parse(string(pageBytes)); err != nil {
			return nil, err
		}
		templates[page] = t
	}
	return templates, nil
}
