// Package handler implements HTTP handlers for the user service.
package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	sharedobserv "observability/shared/otel"
	"observability/user-service/internal/store"
)

// Handler holds service dependencies.
type Handler struct {
	store    *store.Store
	reporter *sharedobserv.Reporter
	tracer   trace.Tracer
}

// New creates a Handler.
func New(s *store.Store, rep *sharedobserv.Reporter) *Handler {
	return &Handler{
		store:    s,
		reporter: rep,
		tracer:   otel.Tracer("user-service"),
	}
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, r *http.Request, code int, msg string) {
	writeJSON(w, code, map[string]interface{}{
		"error":   http.StatusText(code),
		"message": msg,
		"code":    code,
	})
}

// Health handles GET /health
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"service":   "user-service",
		"status":    "ok",
		"timestamp": time.Now().UTC(),
	})
}

// GetUser handles GET /users/{id}
func (h *Handler) GetUser(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "user-service.GetUser",
		trace.WithSpanKind(trace.SpanKindServer))
	defer span.End()

	id := strings.TrimPrefix(r.URL.Path, "/users/")
	if id == "" {
		span.SetStatus(codes.Error, "missing user id")
		writeError(w, r, http.StatusBadRequest, "user id is required")
		return
	}
	span.SetAttributes(attribute.String("user.id", id))

	start := time.Now()
	user, err := h.store.GetUser(id, r.Header.Get("X-Shop-Simulation") == "slow_db")
	duration := time.Since(start).Milliseconds()

	h.reporter.SendMetric(ctx, "db.query.duration", float64(duration), "ms",
		map[string]string{"service": "user-service", "operation": "GetUser"})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		h.reporter.SendLog(ctx, "error", fmt.Sprintf("GetUser failed: %v", err),
			traceID(span), spanID(span), map[string]string{"user_id": id})
		writeError(w, r, http.StatusNotFound, err.Error())
		return
	}

	h.reporter.SendLog(ctx, "info", fmt.Sprintf("user %s fetched successfully", id),
		traceID(span), spanID(span), map[string]string{"user_id": id})

	writeJSON(w, http.StatusOK, user)
}

// CreateUser handles POST /users
func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "user-service.CreateUser",
		trace.WithSpanKind(trace.SpanKindServer))
	defer span.End()

	var req struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		span.SetStatus(codes.Error, "invalid JSON")
		writeError(w, r, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.Name == "" || req.Email == "" {
		span.SetStatus(codes.Error, "name and email required")
		writeError(w, r, http.StatusUnprocessableEntity, "name and email are required")
		return
	}
	span.SetAttributes(attribute.String("user.email", req.Email))

	user, err := h.store.CreateUser(req.Name, req.Email)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		writeError(w, r, http.StatusInternalServerError, err.Error())
		return
	}

	span.SetAttributes(attribute.String("user.id", user.ID))
	h.reporter.SendLog(ctx, "info", fmt.Sprintf("user created: %s (%s)", user.ID, user.Email),
		traceID(span), spanID(span), map[string]string{"user_id": user.ID})
	h.reporter.SendMetric(ctx, "users.created", 1, "count",
		map[string]string{"service": "user-service"})

	writeJSON(w, http.StatusCreated, user)
}

// ListUsers handles GET /users
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	_, span := h.tracer.Start(r.Context(), "user-service.ListUsers")
	defer span.End()

	users := h.store.ListUsers()
	span.SetAttributes(attribute.Int("user.count", len(users)))
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": users, "total": len(users)})
}

// InitiateWorkflow handles POST /workflow — triggers the full user→product→order→payment flow.
func (h *Handler) InitiateWorkflow(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "workflow.initiate",
		trace.WithSpanKind(trace.SpanKindInternal))
	defer span.End()

	var req struct {
		UserID    string `json:"user_id"`
		ProductID string `json:"product_id"`
		Quantity  int    `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.UserID == "" || req.ProductID == "" {
		writeError(w, r, http.StatusUnprocessableEntity, "user_id and product_id are required")
		return
	}
	if req.Quantity <= 0 {
		req.Quantity = 1
	}

	span.SetAttributes(
		attribute.String("workflow.user_id", req.UserID),
		attribute.String("workflow.product_id", req.ProductID),
		attribute.Int("workflow.quantity", req.Quantity),
	)

	start := time.Now()

	// Validate user exists
	user, err := h.store.GetUser(req.UserID, r.Header.Get("X-Shop-Simulation") == "slow_db")
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "user not found")
		h.reporter.SendLog(ctx, "error", fmt.Sprintf("workflow failed: user %s not found", req.UserID),
			traceID(span), spanID(span), nil)
		writeError(w, r, http.StatusNotFound, "user not found: "+err.Error())
		return
	}

	h.reporter.SendLog(ctx, "info",
		fmt.Sprintf("workflow started for user=%s product=%s qty=%d", user.ID, req.ProductID, req.Quantity),
		traceID(span), spanID(span), map[string]string{"user_id": user.ID, "step": "user_validated"})

	// Record workflow duration metric
	duration := time.Since(start).Milliseconds()
	h.reporter.SendMetric(ctx, "workflow.user_validation.duration", float64(duration), "ms",
		map[string]string{"service": "user-service"})

	// Record the full trace for this workflow initiation
	h.reporter.SendTrace(ctx, traceID(span), "workflow.initiate", start, time.Now(), "ok")

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"trace_id":   traceID(span),
		"user":       user,
		"product_id": req.ProductID,
		"quantity":   req.Quantity,
		"status":     "workflow_initiated",
		"message":    "proceed to /products/{id} to continue workflow",
	})
}

// traceID extracts a hex trace ID string from a span.
func traceID(span trace.Span) string {
	return span.SpanContext().TraceID().String()
}

// spanID extracts a hex span ID string from a span.
func spanID(span trace.Span) string {
	return span.SpanContext().SpanID().String()
}

// contextKey is used to store values in context.
type contextKey string

const traceCtxKey contextKey = "otel_trace_ctx"

// WithTraceContext stores a child context derived from an upstream trace.
func WithTraceContext(ctx context.Context, traceCtx context.Context) context.Context {
	return context.WithValue(ctx, traceCtxKey, traceCtx)
}
