// main is the entry point for the Telemetry Ingestion Service.
// It validates incoming telemetry and publishes events to RabbitMQ.
package main

import (
	"context"

	amqp "github.com/rabbitmq/amqp091-go"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"observability/telemetry-ingestion/internal/config"
	"observability/telemetry-ingestion/internal/handler"
	"observability/telemetry-ingestion/internal/publisher"
	sharedmiddleware "observability/shared/middleware"
	sharedmq "observability/shared/rabbitmq"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[ingestion] config error: %v", err)
	}

	log.Printf("[ingestion] starting on port %s", cfg.HTTPPort)

	// Connect to RabbitMQ
	mqClient, err := sharedmq.NewClient(cfg.RabbitMQDSN)
	if err != nil {
		log.Fatalf("[ingestion] RabbitMQ connection failed: %v", err)
	}
	defer mqClient.Close()

	ch, err := mqClient.Channel()
	if err != nil {
		log.Fatalf("[ingestion] failed to open channel: %v", err)
	}

	pub, err := publisher.New(ch)
	if err != nil {
		log.Fatalf("[ingestion] failed to create publisher: %v", err)
	}
	defer pub.Close()

	h := handler.New(pub)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/api/v1/telemetry/logs", h.IngestLog)
	mux.HandleFunc("/api/v1/telemetry/metrics", h.IngestMetric)
	mux.HandleFunc("/api/v1/telemetry/traces", h.IngestTrace)
	mux.HandleFunc("/v1/traces", h.IngestOTLPTraces)

	// Apply security middleware: CORS + secure headers + rate-limit (200 req/s)
	rl := sharedmiddleware.NewRateLimiter(200, time.Second)
	secured := sharedmiddleware.Chain(
		mux,
		sharedmiddleware.SecureHeaders,
		sharedmiddleware.CORS(sharedmiddleware.DefaultCORSConfig()),
		sharedmiddleware.MaxBodySize(1*1024*1024), // 1 MB
		sharedmiddleware.RateLimit(rl),
	)

	srv := &http.Server{
		Addr:         ":" + cfg.HTTPPort,
		Handler:      secured,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	brokerClosed := ch.NotifyClose(make(chan *amqp.Error, 1))

	go func() {
		log.Printf("[ingestion] listening on :%s", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[ingestion] server error: %v", err)
		}
	}()

	select {
	case <-quit:
	case err := <-brokerClosed:
		log.Fatalf("RabbitMQ channel closed: %v", err)
	}
	log.Println("[ingestion] shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	log.Println("[ingestion] stopped")
}
