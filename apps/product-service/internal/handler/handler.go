// Package handler implements HTTP handlers for the product service.
package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"observability/product-service/internal/store"
	sharedobserv "observability/shared/otel"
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
		tracer:   otel.Tracer("product-service"),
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
		"service": "product-service", "status": "ok", "timestamp": time.Now().UTC(),
	})
}

// GetProduct handles GET /products/{id}
func (h *Handler) GetProduct(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "product-service.GetProduct",
		trace.WithSpanKind(trace.SpanKindServer))
	defer span.End()

	id := strings.TrimPrefix(r.URL.Path, "/products/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "product id is required")
		return
	}
	span.SetAttributes(attribute.String("product.id", id))

	start := time.Now()
	product, err := h.store.GetProduct(id, r.Header.Get("X-Shop-Simulation") == "slow_db")
	duration := time.Since(start).Milliseconds()

	h.reporter.SendMetric(ctx, "db.query.duration", float64(duration), "ms",
		map[string]string{"service": "product-service", "operation": "GetProduct"})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		h.reporter.SendLog(ctx, "error", fmt.Sprintf("GetProduct failed: %v", err),
			traceID(span), spanID(span), map[string]string{"product_id": id})
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	h.reporter.SendLog(ctx, "info", fmt.Sprintf("product %s fetched (stock=%d)", id, product.Stock),
		traceID(span), spanID(span), map[string]string{"product_id": id})

	writeJSON(w, http.StatusOK, product)
}

// ListProducts handles GET /products
func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	_, span := h.tracer.Start(r.Context(), "product-service.ListProducts")
	defer span.End()

	products := h.store.ListProducts()
	span.SetAttributes(attribute.Int("product.count", len(products)))
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": products, "total": len(products)})
}

// CheckAvailability handles POST /products/{id}/availability
func (h *Handler) CheckAvailability(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "product-service.CheckAvailability",
		trace.WithSpanKind(trace.SpanKindServer))
	defer span.End()

	// Path: /products/{id}/availability
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/products/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusBadRequest, "product id is required")
		return
	}
	id := parts[0]
	span.SetAttributes(attribute.String("product.id", id))

	var req struct {
		Quantity int `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Quantity <= 0 {
		req.Quantity = 1
	}

	product, err := h.store.GetProduct(id, false)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	span.SetAttributes(
		attribute.Bool("product.available", product.Stock >= req.Quantity),
		attribute.Int("product.requested_qty", req.Quantity),
	)

	available := product.Stock >= req.Quantity
	if !available {
		h.reporter.SendLog(ctx, "warning",
			fmt.Sprintf("product %s unavailable: insufficient stock for qty=%d", id, req.Quantity),
			traceID(span), spanID(span), map[string]string{"product_id": id})
		h.reporter.SendMetric(ctx, "product.stock_miss", 1, "count",
			map[string]string{"product_id": id, "service": "product-service"})
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"product_id": id,
		"quantity":   req.Quantity,
		"available":  available,
		"price":      product.Price,
		"sizes":      product.Sizes,
		"trace_id":   traceID(span),
	})
}

// ReserveStock handles POST /products/{id}/reserve
func (h *Handler) ReserveStock(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "product-service.ReserveStock",
		trace.WithSpanKind(trace.SpanKindServer))
	defer span.End()

	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/products/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusBadRequest, "product id is required")
		return
	}
	id := parts[0]
	span.SetAttributes(attribute.String("product.id", id))

	var req struct {
		Quantity int    `json:"quantity"`
		Action   string `json:"action"`
		Token    string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "invalid reservation")
		return
	}
	var token string
	switch req.Action {
	case "commit", "release":
		if err := h.store.FinishHold(id, req.Token, req.Action == "commit"); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	case "hold":
		var key [16]byte
		if _, err := rand.Read(key[:]); err != nil {
			writeError(w, 500, "could not reserve")
			return
		}
		token = hex.EncodeToString(key[:])
	case "":
		if req.Quantity <= 0 {
			req.Quantity = 1
		}
	default:
		writeError(w, 400, "invalid stock action")
		return
	}
	start := time.Now()
	if err := h.store.ReserveStock(id, req.Quantity, token); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		h.reporter.SendLog(ctx, "error",
			fmt.Sprintf("stock reservation failed for %s qty=%d: %v", id, req.Quantity, err),
			traceID(span), spanID(span), map[string]string{"product_id": id})
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	duration := time.Since(start).Milliseconds()
	h.reporter.SendMetric(ctx, "product.reservation.duration", float64(duration), "ms",
		map[string]string{"service": "product-service"})
	h.reporter.SendMetric(ctx, "product.units_reserved", float64(req.Quantity), "units",
		map[string]string{"product_id": id, "service": "product-service"})
	h.reporter.SendLog(ctx, "info",
		fmt.Sprintf("reserved %d units of product %s", req.Quantity, id),
		traceID(span), spanID(span), map[string]string{"product_id": id})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"product_id": id,
		"quantity":   req.Quantity,
		"reserved":   true,
		"token":      token,
		"trace_id":   traceID(span),
	})
}
