// Package handler implements HTTP handlers for the payment service.
package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"observability/payment-service/internal/simulation"
	"observability/payment-service/internal/store"
	sharedobserv "observability/shared/otel"
)

// Handler holds service dependencies.
type Handler struct {
	store     *store.Store
	reporter  *sharedobserv.Reporter
	simulator *simulation.Simulator
	tracer    trace.Tracer
}

// New creates a Handler.
func New(s *store.Store, rep *sharedobserv.Reporter, sim *simulation.Simulator) *Handler {
	return &Handler{
		store:     s,
		reporter:  rep,
		simulator: sim,
		tracer:    otel.Tracer("payment-service"),
	}
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]interface{}{
		"error": http.StatusText(code), "message": msg, "code": code,
	})
}

func traceID(span trace.Span) string { return span.SpanContext().TraceID().String() }
func spanID(span trace.Span) string  { return span.SpanContext().SpanID().String() }

// Health handles GET /health
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"service": "payment-service", "status": "ok", "timestamp": time.Now().UTC(),
	})
}

// ProcessPayment handles POST /payments
// This is the terminal step in the user→product→order→payment workflow.
func (h *Handler) ProcessPayment(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "payment-service.ProcessPayment",
		trace.WithSpanKind(trace.SpanKindServer))
	defer span.End()

	var req struct {
		OrderID string  `json:"order_id"`
		UserID  string  `json:"user_id"`
		Amount  float64 `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.OrderID == "" || req.UserID == "" {
		writeError(w, http.StatusUnprocessableEntity, "order_id and user_id are required")
		return
	}
	span.SetAttributes(
		attribute.String("payment.order_id", req.OrderID),
		attribute.String("payment.user_id", req.UserID),
		attribute.Float64("payment.amount", req.Amount),
	)

	start := time.Now()

	// Each test request carries its own fault. Concurrent checkouts stay independent.
	decline := false
	switch r.Header.Get("X-Shop-Simulation") {
	case simulation.ScenarioTimeout:
		h.simulator.InjectTimeout(ctx)
		span.SetStatus(codes.Error, "timeout")
		writeError(w, http.StatusServiceUnavailable, "payment service timeout")
		return
	case simulation.ScenarioSlowDB:
		h.simulator.InjectSlowDB(ctx, "ProcessPayment")
	case simulation.ScenarioPaymentFailure:
		percent, err := strconv.Atoi(r.Header.Get("X-Failure-Percent"))
		if err != nil || percent < 0 || percent > 100 {
			writeError(w, http.StatusBadRequest, "failure percentage must be between 0 and 100")
			return
		}
		decline = rand.Intn(100) < percent
	}

	if decline {
		failReason := "payment gateway declined: insufficient funds"
		p := h.store.RecordPayment(req.OrderID, req.UserID, req.Amount, store.StatusFailed, failReason)

		span.RecordError(errors.New(failReason))
		span.SetStatus(codes.Error, failReason)
		span.SetAttributes(attribute.String("payment.id", p.ID))

		h.reporter.SendLog(ctx, "error",
			fmt.Sprintf("payment %s FAILED for order=%s amount=%.2f: %s", p.ID, req.OrderID, req.Amount, failReason),
			traceID(span), spanID(span),
			map[string]string{"payment_id": p.ID, "order_id": req.OrderID, "simulation": "payment_failure"})
		h.reporter.SendMetric(ctx, "payment.failed", 1, "count",
			map[string]string{"service": "payment-service", "reason": "declined"})
		h.reporter.SendMetric(ctx, "response_time", float64(time.Since(start).Milliseconds()), "ms",
			map[string]string{"service": "payment-service", "status": "failed"})

		writeJSON(w, http.StatusPaymentRequired, map[string]interface{}{
			"payment_id": p.ID,
			"status":     "failed",
			"reason":     failReason,
			"trace_id":   traceID(span),
		})
		return
	}

	// Successful payment path
	p := h.store.RecordPayment(req.OrderID, req.UserID, req.Amount, store.StatusSuccess, "")
	duration := time.Since(start).Milliseconds()

	span.SetAttributes(
		attribute.String("payment.id", p.ID),
		attribute.String("payment.status", "success"),
	)
	span.SetStatus(codes.Ok, "")

	h.reporter.SendLog(ctx, "info",
		fmt.Sprintf("payment %s SUCCESS order=%s amount=%.2f user=%s", p.ID, req.OrderID, req.Amount, req.UserID),
		traceID(span), spanID(span),
		map[string]string{"payment_id": p.ID, "order_id": req.OrderID, "user_id": req.UserID})
	h.reporter.SendMetric(ctx, "payment.success", 1, "count",
		map[string]string{"service": "payment-service"})
	h.reporter.SendMetric(ctx, "payment.amount", req.Amount, "USD",
		map[string]string{"service": "payment-service"})
	h.reporter.SendMetric(ctx, "response_time", float64(duration), "ms",
		map[string]string{"service": "payment-service", "status": "success"})

	writeJSON(w, http.StatusOK, p)
}

// GetPayment handles GET /payments/{id}
func (h *Handler) GetPayment(w http.ResponseWriter, r *http.Request) {
	_, span := h.tracer.Start(r.Context(), "payment-service.GetPayment")
	defer span.End()

	id := strings.TrimPrefix(r.URL.Path, "/payments/")
	p, err := h.store.GetPayment(id)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// ListPayments handles GET /payments
func (h *Handler) ListPayments(w http.ResponseWriter, r *http.Request) {
	_, span := h.tracer.Start(r.Context(), "payment-service.ListPayments")
	defer span.End()

	orderID := r.URL.Query().Get("order_id")
	payments := h.store.ListPayments(orderID)
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": payments, "total": len(payments)})
}

// TriggerSimulation handles POST /simulate
// Accepts a JSON body with scenario parameters and injects failures on demand.
func (h *Handler) TriggerSimulation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	ctx, span := h.tracer.Start(r.Context(), "payment-service.TriggerSimulation")
	defer span.End()

	var req struct {
		Scenario string `json:"scenario"`
		Count    int    `json:"count,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	if req.Count < 0 || req.Count > 200 {
		writeError(w, http.StatusBadRequest, "burst count must be 1 to 200")
		return
	}
	if req.Count == 0 {
		req.Count = 20
	}

	switch req.Scenario {
	case simulation.ScenarioHighTraffic:
		go h.simulator.EmitHighTrafficBurst(ctx, req.Count)
		writeJSON(w, http.StatusAccepted, map[string]string{
			"scenario": req.Scenario, "status": "triggered",
			"message": fmt.Sprintf("emitting %d synthetic requests", req.Count),
		})
	case "error_burst":
		go h.simulator.EmitErrorBurst(ctx, req.Count)
		writeJSON(w, http.StatusAccepted, map[string]string{
			"scenario": req.Scenario, "status": "triggered",
			"message": fmt.Sprintf("emitting %d synthetic errors", req.Count),
		})
	default:
		writeError(w, http.StatusBadRequest,
			"unknown scenario; supported: high_traffic, error_burst")
	}
}

// GetSimulationStatus handles GET /simulate/status
func (h *Handler) GetSimulationStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"service": "payment-service",
		"scenarios": map[string]string{
			"POST /simulate {\"scenario\":\"high_traffic\",\"count\":50}": "emit synthetic high-traffic burst",
			"POST /simulate {\"scenario\":\"error_burst\",\"count\":30}":  "emit synthetic error burst",
		},
		"hint": "Run checkout faults and bursts from ShopEngine /simulate. Faults expire with each request.",
	})
}
