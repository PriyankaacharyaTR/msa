// main is the entry point for the Metrics Aggregation Service.
// It consumes metric events from RabbitMQ, aggregates them, and stores results in SQLite.
package main

import (
	"context"

	amqp "github.com/rabbitmq/amqp091-go"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"observability/metrics-aggregation/internal/config"
	"observability/metrics-aggregation/internal/consumer"
	"observability/metrics-aggregation/internal/handler"
	"observability/metrics-aggregation/internal/store"
	sharedmq "observability/shared/rabbitmq"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[metrics-aggregation] config error: %v", err)
	}

	log.Printf("[metrics-aggregation] starting on port %s, window=%s", cfg.HTTPPort, cfg.WindowDuration)

	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0755); err != nil {
		log.Fatalf("[metrics-aggregation] create data dir: %v", err)
	}

	s, err := store.New(cfg.DBPath)
	if err != nil {
		log.Fatalf("[metrics-aggregation] store init failed: %v", err)
	}
	defer s.Close()

	mqClient, err := sharedmq.NewClient(cfg.RabbitMQDSN)
	if err != nil {
		log.Fatalf("[metrics-aggregation] RabbitMQ connection failed: %v", err)
	}
	defer mqClient.Close()

	ch, err := mqClient.Channel()
	if err != nil {
		log.Fatalf("[metrics-aggregation] channel error: %v", err)
	}

	cons, err := consumer.New(ch, s, cfg.PrefetchCount, cfg.WindowDuration)
	if err != nil {
		log.Fatalf("[metrics-aggregation] consumer init failed: %v", err)
	}

	h := handler.New(s)
	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/api/v1/metrics/aggregations", h.GetAggregations)
	mux.HandleFunc("/api/v1/metrics/raw", h.GetRawMetrics)

	srv := &http.Server{
		Addr:         ":" + cfg.HTTPPort,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	brokerClosed := ch.NotifyClose(make(chan *amqp.Error, 1))
	done := make(chan struct{})

	go func() {
		log.Printf("[metrics-aggregation] HTTP listening on :%s", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[metrics-aggregation] server error: %v", err)
		}
	}()

	go func() {
		if err := cons.Start(done); err != nil {
			log.Fatalf("[metrics-aggregation] consumer error: %v", err)
		}
	}()

	select {
	case <-quit:
	case err := <-brokerClosed:
		log.Fatalf("RabbitMQ channel closed: %v", err)
	}
	log.Println("[metrics-aggregation] shutting down...")
	close(done)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	log.Println("[metrics-aggregation] stopped")
}
