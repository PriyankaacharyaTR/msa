// main is the entry point for the Product Service sample application.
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

	"observability/product-service/internal/config"
	"observability/product-service/internal/handler"
	"observability/product-service/internal/store"
	sharedobserv "observability/shared/otel"
)

func main() {
	cfg := config.Load()
	log.Printf("[product-service] starting on port %s", cfg.HTTPPort)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	otelCfg := sharedobserv.Config{
		ServiceName:    "product-service",
		ServiceVersion: "1.0.0",
		Environment:    cfg.Environment,
		OTLPEndpoint:   cfg.OTLPEndpoint,
	}
	provider, err := sharedobserv.New(ctx, otelCfg)
	if err != nil {
		log.Printf("[product-service] OTel init warning: %v", err)
	}

	reporter := sharedobserv.NewReporter("product-service", cfg.TelemetryURL)
	s := store.New()
	h := handler.New(s, reporter, cfg.SimulateSlowDB)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/products", func(w http.ResponseWriter, r *http.Request) {
		h.ListProducts(w, r)
	})
	mux.HandleFunc("/products/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/availability") {
			h.CheckAvailability(w, r)
		} else if strings.HasSuffix(r.URL.Path, "/reserve") {
			h.ReserveStock(w, r)
		} else {
			h.GetProduct(w, r)
		}
	})

	traced := sharedobserv.TraceMiddleware("product-service", mux)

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
		log.Printf("[product-service] HTTP listening on :%s", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[product-service] server error: %v", err)
		}
	}()

	reporter.SendLog(context.Background(), "info", "product-service started",
		"", "", map[string]string{"port": cfg.HTTPPort})

	<-quit
	log.Println("[product-service] shutting down...")
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	srv.Shutdown(shutCtx)
	reporter.Close()
	if provider != nil {
		provider.Shutdown(shutCtx)
	}
}
