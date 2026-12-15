// main is the entry point for the Query and Dashboard API.
// It provides a unified REST interface that proxies to all sibling services.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"observability/query-api/internal/config"
	"observability/query-api/internal/handler"
	"observability/query-api/internal/store"
	sharedmiddleware "observability/shared/middleware"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[query-api] config error: %v", err)
	}

	log.Printf("[query-api] starting on port %s", cfg.HTTPPort)

	client := store.New(cfg.LogsServiceURL, cfg.MetricsServiceURL, cfg.AnomalyServiceURL, cfg.TelemetryIngestionURL)
	h := handler.New(client)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/api/v1/services/health", h.GetServiceHealth)
	mux.HandleFunc("/api/v1/dashboard", h.GetDashboard)
	mux.HandleFunc("/api/v1/query/logs", h.GetLogs)
	mux.HandleFunc("/api/v1/query/metrics", h.GetMetrics)
	mux.HandleFunc("/api/v1/query/anomalies", h.GetAnomalies)
	mux.HandleFunc("/api/v1/query/alerts", h.GetAlerts)

	rl := sharedmiddleware.NewRateLimiter(300, time.Second)
	secured := sharedmiddleware.Chain(
		mux,
		sharedmiddleware.SecureHeaders,
		sharedmiddleware.CORS(sharedmiddleware.DefaultCORSConfig()),
		sharedmiddleware.RateLimit(rl),
	)

	srv := &http.Server{
		Addr:         ":" + cfg.HTTPPort,
		Handler:      secured,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("[query-api] HTTP listening on :%s", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[query-api] server error: %v", err)
		}
	}()

	<-quit
	log.Println("[query-api] shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	log.Println("[query-api] stopped")
}
