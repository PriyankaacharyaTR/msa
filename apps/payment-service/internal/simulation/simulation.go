// Package simulation provides configurable failure injection for testing
// the observability platform's anomaly detection capabilities.
package simulation

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"time"

	sharedobserv "observability/shared/otel"
)

// Scenario names
const (
	ScenarioPaymentFailure = "payment_failure"
	ScenarioSlowDB         = "slow_db"
	ScenarioTimeout        = "timeout"
	ScenarioHighTraffic    = "high_traffic"
	ScenarioHTTP500        = "http_500"
)

// Config holds the simulation parameters.
type Config struct {
	PaymentFailureRate float64
	SlowDB             bool
	Timeout            bool
	HighTraffic        bool
}

// Simulator injects failures and anomalies into service behaviour.
type Simulator struct {
	cfg      Config
	reporter *sharedobserv.Reporter
	service  string
}

// New creates a Simulator.
func New(cfg Config, reporter *sharedobserv.Reporter, serviceName string) *Simulator {
	return &Simulator{cfg: cfg, reporter: reporter, service: serviceName}
}

// ShouldFailPayment returns true with probability = PaymentFailureRate.
func (s *Simulator) ShouldFailPayment() bool {
	if s.cfg.PaymentFailureRate <= 0 {
		return false
	}
	return rand.Float64() < s.cfg.PaymentFailureRate
}

// InjectSlowDB sleeps for the configured duration if slow-DB simulation is on.
// Returns the actual sleep duration.
func (s *Simulator) InjectSlowDB(ctx context.Context, operation string) time.Duration {
	if !s.cfg.SlowDB {
		return 0
	}
	delay := 2500 * time.Millisecond
	log.Printf("[simulation:%s] injecting slow DB delay (%s) for %s", s.service, delay, operation)
	s.reporter.SendLog(ctx, "warning",
		fmt.Sprintf("slow DB response injected: %s took >%s", operation, delay),
		"", "", map[string]string{"simulation": ScenarioSlowDB, "operation": operation})
	s.reporter.SendMetric(ctx, "db.query.duration", float64(delay.Milliseconds()), "ms",
		map[string]string{"service": s.service, "operation": operation, "simulated": "true"})
	time.Sleep(delay)
	return delay
}

// InjectTimeout sleeps long enough to trigger a client-side timeout.
func (s *Simulator) InjectTimeout(ctx context.Context) bool {
	if !s.cfg.Timeout {
		return false
	}
	delay := 15 * time.Second
	log.Printf("[simulation:%s] injecting service timeout (%s)", s.service, delay)
	s.reporter.SendLog(ctx, "error",
		fmt.Sprintf("service timeout simulated: %s", delay),
		"", "", map[string]string{"simulation": ScenarioTimeout})
	s.reporter.SendMetric(ctx, "payment.timeout", 1, "count",
		map[string]string{"service": s.service, "simulated": "true"})
	time.Sleep(delay)
	return true
}

// EmitHighTrafficBurst sends a burst of log and metric events to simulate
// elevated request traffic. Used to trigger anomaly detection.
func (s *Simulator) EmitHighTrafficBurst(ctx context.Context, requestCount int) {
	if !s.cfg.HighTraffic {
		return
	}
	log.Printf("[simulation:%s] emitting high-traffic burst (%d requests)", s.service, requestCount)
	for i := 0; i < requestCount; i++ {
		s.reporter.SendLog(ctx, "info",
			fmt.Sprintf("simulated payment request %d/%d", i+1, requestCount),
			"", "", map[string]string{"simulation": ScenarioHighTraffic})
		s.reporter.SendMetric(ctx, "payment.requests", 1, "count",
			map[string]string{"service": s.service, "simulated": "true"})
		// Simulate varying response times
		latency := 100 + float64(rand.Intn(4000)) // 100ms – 4100ms
		s.reporter.SendMetric(ctx, "response_time", latency, "ms",
			map[string]string{"service": s.service, "simulated": "true"})
	}
	s.reporter.SendLog(ctx, "warning",
		fmt.Sprintf("high traffic burst complete: %d requests simulated", requestCount),
		"", "", map[string]string{"simulation": ScenarioHighTraffic})
}

// EmitErrorBurst sends a burst of error logs to trigger error-rate anomaly detection.
func (s *Simulator) EmitErrorBurst(ctx context.Context, count int) {
	log.Printf("[simulation:%s] emitting error burst (%d errors)", s.service, count)
	for i := 0; i < count; i++ {
		s.reporter.SendLog(ctx, "error",
			fmt.Sprintf("simulated error %d/%d: payment gateway rejected transaction", i+1, count),
			"", "", map[string]string{"simulation": "error_burst", "error_code": "GATEWAY_ERROR"})
		s.reporter.SendMetric(ctx, "payment.errors", 1, "count",
			map[string]string{"service": s.service, "simulated": "true"})
	}
}
