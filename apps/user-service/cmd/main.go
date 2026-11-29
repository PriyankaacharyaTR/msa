// main is the entry point for the User Service sample application.
// It demonstrates OpenTelemetry instrumentation sending telemetry to the
// observability platform via the Telemetry Ingestion Service.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"observability/user-service/internal/config"
	"observability/user-service/internal/handler"
	"observability/user-service/internal/store"
	sharedobserv "observability/shared/otel"
)

func main() {
	cfg := config.Load()
	log.Printf("[user-service] starting on port %s (env=%s)", cfg.HTTPPort, cfg.Environment)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Initialise OpenTelemetry providers.
	otelCfg := sharedobserv.Config{
		ServiceName:    "user-service",
		ServiceVersion: "1.0.0",
		Environment:    cfg.Environment,
		OTLPEndpoint:   cfg.OTLPEndpoint,
	}
	provider, err := sharedobserv.New(ctx, otelCfg)
	if err != nil {
		// OTel failure is non-fatal — log and continue without tracing.
		log.Printf("[user-service] OTel init warning: %v", err)
	}

	// Telemetry reporter for direct HTTP delivery to ingestion service.
	reporter := sharedobserv.NewReporter("user-service", cfg.TelemetryURL)

	s := store.New()
	h := handler.New(s, reporter, cfg.SimulateSlowDB)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/users", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.CreateUser(w, r)
		} else {
			h.ListUsers(w, r)
		}
	})
	mux.HandleFunc("/users/", h.GetUser)
	mux.HandleFunc("/workflow", h.InitiateWorkflow)

	// Wrap the entire mux with OpenTelemetry server-span middleware.
	traced := sharedobserv.TraceMiddleware("user-service", mux)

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
		log.Printf("[user-service] HTTP listening on :%s", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[user-service] server error: %v", err)
		}
	}()

	reporter.SendLog(context.Background(), "info", "user-service started",
		"", "", map[string]string{"port": cfg.HTTPPort})

	<-quit
	log.Println("[user-service] shutting down...")

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	srv.Shutdown(shutCtx)
	reporter.Close()
	if provider != nil {
		provider.Shutdown(shutCtx)
	}
	log.Println("[user-service] stopped")
}
