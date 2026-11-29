// main is the entry point for the Order Service sample application.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"observability/order-service/internal/config"
	"observability/order-service/internal/handler"
	"observability/order-service/internal/store"
	sharedobserv "observability/shared/otel"
)

func main() {
	cfg := config.Load()
	log.Printf("[order-service] starting on port %s", cfg.HTTPPort)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	otelCfg := sharedobserv.Config{
		ServiceName:    "order-service",
		ServiceVersion: "1.0.0",
		Environment:    cfg.Environment,
		OTLPEndpoint:   cfg.OTLPEndpoint,
	}
	provider, err := sharedobserv.New(ctx, otelCfg)
	if err != nil {
		log.Printf("[order-service] OTel init warning: %v", err)
	}

	reporter := sharedobserv.NewReporter("order-service", cfg.TelemetryURL)
	s := store.New()
	h := handler.New(s, reporter, cfg.PaymentServiceURL, cfg.ProductServiceURL,
		cfg.SimulateSlowDB, cfg.SimulateHTTP500)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/orders", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.CreateOrder(w, r)
		} else {
			h.ListOrders(w, r)
		}
	})
	mux.HandleFunc("/orders/", func(w http.ResponseWriter, r *http.Request) {
		if strings.Count(r.URL.Path, "/") == 2 {
			h.GetOrder(w, r)
		} else {
			http.NotFound(w, r)
		}
	})

	traced := sharedobserv.TraceMiddleware("order-service", mux)

	srv := &http.Server{
		Addr:         ":" + cfg.HTTPPort,
		Handler:      traced,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("[order-service] HTTP listening on :%s", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[order-service] server error: %v", err)
		}
	}()

	reporter.SendLog(context.Background(), "info", "order-service started",
		"", "", map[string]string{"port": cfg.HTTPPort})

	<-quit
	log.Println("[order-service] shutting down...")
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	srv.Shutdown(shutCtx)
	reporter.Close()
	if provider != nil {
		provider.Shutdown(shutCtx)
	}
}
