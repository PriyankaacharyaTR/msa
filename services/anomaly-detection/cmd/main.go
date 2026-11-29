// main is the entry point for the Anomaly Detection Service.
// It polls sibling services, detects anomalies, and stores alerts in SQLite.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"observability/anomaly-detection/internal/config"
	"observability/anomaly-detection/internal/detector"
	"observability/anomaly-detection/internal/handler"
	"observability/anomaly-detection/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[anomaly-detection] config error: %v", err)
	}
	log.Printf("[anomaly-detection] starting on port %s (eval_interval=%ds)", cfg.HTTPPort, cfg.EvalIntervalSeconds)

	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0755); err != nil {
		log.Fatalf("[anomaly-detection] create data dir: %v", err)
	}

	s, err := store.New(cfg.DBPath)
	if err != nil {
		log.Fatalf("[anomaly-detection] store init failed: %v", err)
	}
	defer s.Close()

	thresholds := detector.Thresholds{
		HighResponseTimeMs:  cfg.HighResponseTimeMs,
		ErrorRatePercent:    cfg.ErrorRateThreshold,
		CPUPercent:          cfg.CPUThreshold,
		MemoryPercent:       cfg.MemoryThreshold,
		TrafficSpikeRatio:   cfg.TrafficSpikeRatio,
		DedupeWindowSeconds: cfg.DedupeWindowSeconds,
	}
	det := detector.New(s, cfg.MetricsServiceURL, cfg.LogsServiceURL, thresholds)

	h := handler.New(s)
	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/api/v1/anomalies", h.GetAnomalies)
	mux.HandleFunc("/api/v1/alerts", h.GetAlerts)
	mux.HandleFunc("/api/v1/alerts/", h.UpdateAlertStatus)
	mux.HandleFunc("/api/v1/stats", h.GetStats)
	mux.HandleFunc("/api/v1/thresholds", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.UpsertThreshold(w, r)
		} else {
			h.GetThresholds(w, r)
		}
	})

	srv := &http.Server{
		Addr:         ":" + cfg.HTTPPort,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	ticker := time.NewTicker(time.Duration(cfg.EvalIntervalSeconds) * time.Second)
	defer ticker.Stop()

	go func() {
		log.Printf("[anomaly-detection] HTTP listening on :%s", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[anomaly-detection] server error: %v", err)
		}
	}()

	go func() {
		log.Printf("[anomaly-detection] detection loop every %ds", cfg.EvalIntervalSeconds)
		for range ticker.C {
			det.EvaluateAll()
		}
	}()

	<-quit
	log.Println("[anomaly-detection] shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	log.Println("[anomaly-detection] stopped")
}
