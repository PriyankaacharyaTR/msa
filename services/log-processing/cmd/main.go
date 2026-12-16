// main is the entry point for the Log Processing Service.
// It consumes log events from RabbitMQ, normalizes them, and stores them in SQLite.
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

	"observability/log-processing/internal/config"
	"observability/log-processing/internal/consumer"
	"observability/log-processing/internal/handler"
	"observability/log-processing/internal/store"
	sharedmq "observability/shared/rabbitmq"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[log-processing] config error: %v", err)
	}

	log.Printf("[log-processing] starting on port %s", cfg.HTTPPort)

	// Ensure the data directory exists
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0755); err != nil {
		log.Fatalf("[log-processing] create data dir: %v", err)
	}

	// Open SQLite
	s, err := store.New(cfg.DBPath)
	if err != nil {
		log.Fatalf("[log-processing] store init failed: %v", err)
	}
	defer s.Close()

	// Connect to RabbitMQ
	mqClient, err := sharedmq.NewClient(cfg.RabbitMQDSN)
	if err != nil {
		log.Fatalf("[log-processing] RabbitMQ connection failed: %v", err)
	}
	defer mqClient.Close()

	ch, err := mqClient.Channel()
	if err != nil {
		log.Fatalf("[log-processing] channel error: %v", err)
	}

	cons, err := consumer.New(ch, s, cfg.PrefetchCount)
	if err != nil {
		log.Fatalf("[log-processing] consumer init failed: %v", err)
	}

	h := handler.New(s)
	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/api/v1/logs", h.SearchLogs)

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
		log.Printf("[log-processing] HTTP listening on :%s", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[log-processing] server error: %v", err)
		}
	}()

	go func() {
		if err := cons.Start(done); err != nil {
			log.Fatalf("[log-processing] consumer error: %v", err)
		}
	}()

	select {
	case <-quit:
	case err := <-brokerClosed:
		log.Fatalf("RabbitMQ channel closed: %v", err)
	}
	log.Println("[log-processing] shutting down...")
	close(done)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	log.Println("[log-processing] stopped")
}
