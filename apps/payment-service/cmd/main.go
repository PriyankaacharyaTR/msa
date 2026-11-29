// main is the entry point for the Payment Service sample application.
// It is the terminal service in the e-commerce workflow and includes
// configurable failure injection for observability testing.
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

	"observability/payment-service/internal/config"
	"observability/payment-service/internal/handler"
	"observability/payment-service/internal/simulation"
	"observability/payment-service/internal/store"
	sharedobserv "observability/shared/otel"
)

func main() {
	cfg := config.Load()
	log.Printf("[payment-service] starting on port %s (failure_rate=%.0f%%)",
		cfg.HTTPPort, cfg.SimulatePaymentFailureRate*100)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	otelCfg := sharedobserv.Config{
		ServiceName:    "payment-service",
		ServiceVersion: "1.0.0",
		Environment:    cfg.Environment,
		OTLPEndpoint:   cfg.OTLPEndpoint,
	}
	provider, err := sharedobserv.New(ctx, otelCfg)
	if err != nil {
		log.Printf("[payment-service] OTel init warning: %v", err)
	}

	reporter := sharedobserv.NewReporter("payment-service", cfg.TelemetryURL)

	simCfg := simulation.Config{
		PaymentFailureRate: cfg.SimulatePaymentFailureRate,
		SlowDB:             cfg.SimulateSlowDB,
		Timeout:            cfg.SimulateTimeout,
		HighTraffic:        cfg.SimulateHighTraffic,
	}
	sim := simulation.New(simCfg, reporter, "payment-service")

	s := store.New()
	h := handler.New(s, reporter, sim)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/payments", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.ProcessPayment(w, r)
		} else {
			h.ListPayments(w, r)
		}
	})
	mux.HandleFunc("/payments/", func(w http.ResponseWriter, r *http.Request) {
		if strings.Count(r.URL.Path, "/") == 2 {
			h.GetPayment(w, r)
		} else {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/simulate", h.TriggerSimulation)
	mux.HandleFunc("/simulate/status", h.GetSimulationStatus)

	traced := sharedobserv.TraceMiddleware("payment-service", mux)

	srv := &http.Server{
		Addr:         ":" + cfg.HTTPPort,
		Handler:      traced,
		ReadTimeout:  30 * time.Second, // longer for timeout simulation
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("[payment-service] HTTP listening on :%s", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[payment-service] server error: %v", err)
		}
	}()

	reporter.SendLog(context.Background(), "info", "payment-service started",
		"", "", map[string]string{"port": cfg.HTTPPort})

	// If high-traffic simulation is enabled, emit an initial burst on startup.
	if cfg.SimulateHighTraffic {
		log.Println("[payment-service] emitting startup high-traffic burst")
		go sim.EmitHighTrafficBurst(context.Background(), 30)
	}

	<-quit
	log.Println("[payment-service] shutting down...")
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutCancel()
	srv.Shutdown(shutCtx)
	reporter.Close()
	if provider != nil {
		provider.Shutdown(shutCtx)
	}
}
