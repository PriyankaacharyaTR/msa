// Package handler implements HTTP handlers for the order service.
// It calls the payment service, propagating trace context across service boundaries.
package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"observability/order-service/internal/store"
	sharedobserv "observability/shared/otel"
)

// Handler holds service dependencies.
type Handler struct {
	store      *store.Store
	reporter   *sharedobserv.Reporter
	tracer     trace.Tracer
	httpClient *http.Client
	paymentURL string
	productURL string
}

// New creates a Handler.
func New(s *store.Store, rep *sharedobserv.Reporter, paymentURL, productURL string) *Handler {
	return &Handler{
		store:      s,
		reporter:   rep,
		tracer:     otel.Tracer("order-service"),
		httpClient: sharedobserv.NewTracedClient(),
		paymentURL: paymentURL,
		productURL: productURL,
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
		"service": "order-service", "status": "ok", "timestamp": time.Now().UTC(),
	})
}

var productIDPattern = regexp.MustCompile("^p-[0-9]+$")

// CreateOrder handles POST /orders
// It checks product availability, creates the order, and calls the payment service.
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "order-service.CreateOrder",
		trace.WithSpanKind(trace.SpanKindServer))
	defer span.End()

	// Simulation settings belong to this checkout only, including downstream calls.
	w.Header().Set("X-Trace-ID", traceID(span))
	scenario := r.Header.Get("X-Shop-Simulation")
	if scenario == "http_500" {
		span.SetStatus(codes.Error, "simulated HTTP 500")
		h.reporter.SendLog(ctx, "error", "simulated HTTP 500 error on CreateOrder",
			traceID(span), spanID(span), map[string]string{"simulation": "http_500"})
		h.reporter.SendMetric(ctx, "order.error.simulated", 1, "count",
			map[string]string{"type": "http_500", "service": "order-service"})
		writeError(w, http.StatusInternalServerError, "simulated internal server error")
		return
	}

	var req struct {
		UserID    string          `json:"user_id"`
		ProductID string          `json:"product_id"`
		Size      string          `json:"size"`
		Delivery  *store.Delivery `json:"delivery"`
		Quantity  int             `json:"quantity"`
		Amount    float64         `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.UserID == "" || !productIDPattern.MatchString(req.ProductID) {
		writeError(w, http.StatusUnprocessableEntity, "user_id and product_id are required")
		return
	}
	if req.Quantity <= 0 {
		req.Quantity = 1
	}
	span.SetAttributes(
		attribute.String("order.user_id", req.UserID),
		attribute.String("order.product_id", req.ProductID),
		attribute.Int("order.quantity", req.Quantity),
		attribute.Float64("order.amount", req.Amount),
	)

	// --- Step 1: Check product availability ---
	product, err := h.checkProductAvailability(ctx, req.ProductID, req.Quantity)
	if err != nil || !product.Available {
		msg := fmt.Sprintf("product %s not available for qty=%d", req.ProductID, req.Quantity)
		if err != nil {
			msg = err.Error()
		}
		span.SetStatus(codes.Error, msg)
		h.reporter.SendLog(ctx, "error", "CreateOrder: "+msg,
			traceID(span), spanID(span), map[string]string{"product_id": req.ProductID})
		writeError(w, http.StatusConflict, msg)
		return
	}

	// Price every order from the product service. Storefront orders also reserve
	// inventory. Telemetry simulations retain their non-consuming behavior.
	amount := math.Round(product.Price*100) * float64(req.Quantity) / 100
	if req.Delivery != nil {
		if amount <= 0 || math.Round(req.Amount*100) != math.Round(amount*100) {
			writeError(w, http.StatusConflict, "Price changed. Refresh your cart before checkout.")
			return
		}
		if (len(product.Sizes) > 0 && !slices.Contains(product.Sizes, req.Size)) || (len(product.Sizes) == 0 && req.Size != "") {
			writeError(w, http.StatusUnprocessableEntity, "Choose an available size.")
			return
		}
	}
	req.Amount = amount
	span.SetAttributes(attribute.Float64("order.amount", amount))
	paid := false
	if req.Delivery != nil {
		token, err := h.stockAction(ctx, req.ProductID, req.Quantity, "hold", "")
		if err != nil || token == "" {
			span.SetStatus(codes.Error, "reservation failed")
			writeError(w, http.StatusConflict, "Could not reserve this item. Refresh the cart and try again.")
			return
		}
		defer func() {
			action := "release"
			if paid {
				action = "commit"
			}
			if _, err := h.stockAction(context.WithoutCancel(ctx), req.ProductID, req.Quantity, action, token); err != nil {
				log.Printf("stock %s for %s failed: %v", action, req.ProductID, err)
			}
		}()
	}

	// --- Step 2: Create order record ---
	start := time.Now()
	order, err := h.store.CreateOrder(req.UserID, req.ProductID, req.Quantity, req.Amount, traceID(span), scenario == "slow_order", req.Size, req.Delivery)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	dbDuration := time.Since(start).Milliseconds()

	span.SetAttributes(attribute.String("order.id", order.ID))
	h.reporter.SendMetric(ctx, "db.query.duration", float64(dbDuration), "ms",
		map[string]string{"service": "order-service", "operation": "CreateOrder"})
	h.reporter.SendLog(ctx, "info",
		fmt.Sprintf("order %s created for user=%s product=%s", order.ID, req.UserID, req.ProductID),
		traceID(span), spanID(span), map[string]string{"order_id": order.ID})

	// --- Step 3: Call payment service ---
	payResult, err := h.callPaymentService(ctx, order.ID, req.UserID, req.Amount, scenario, r.Header.Get("X-Failure-Percent"))
	if err != nil {
		h.store.UpdateStatus(order.ID, store.StatusFailed)
		span.RecordError(err)
		span.SetStatus(codes.Error, "payment failed: "+err.Error())
		h.reporter.SendLog(ctx, "error",
			fmt.Sprintf("payment failed for order %s: %v", order.ID, err),
			traceID(span), spanID(span), map[string]string{"order_id": order.ID})
		h.reporter.SendMetric(ctx, "order.payment_failed", 1, "count",
			map[string]string{"service": "order-service"})
		if errors.Is(err, context.DeadlineExceeded) {
			writeError(w, http.StatusGatewayTimeout, "Payment did not respond within 10 seconds")
		} else {
			writeError(w, http.StatusPaymentRequired, "payment failed: "+err.Error())
		}
		return
	}

	paid = true
	h.store.UpdateStatus(order.ID, store.StatusConfirmed)
	span.SetStatus(codes.Ok, "")
	h.reporter.SendMetric(ctx, "order.created", 1, "count",
		map[string]string{"service": "order-service"})
	h.reporter.SendMetric(ctx, "order.revenue", req.Amount, "USD",
		map[string]string{"service": "order-service"})
	h.reporter.SendLog(ctx, "info",
		fmt.Sprintf("order %s confirmed, payment=%s", order.ID, payResult.PaymentID),
		traceID(span), spanID(span), map[string]string{"order_id": order.ID, "payment_id": payResult.PaymentID})

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"order":    order,
		"payment":  payResult,
		"trace_id": traceID(span),
	})
}

// GetOrder handles GET /orders/{id}
func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	_, span := h.tracer.Start(r.Context(), "order-service.GetOrder")
	defer span.End()

	id := strings.TrimPrefix(r.URL.Path, "/orders/")
	order, err := h.store.GetOrder(id)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, order)
}

// ListOrders handles GET /orders
func (h *Handler) ListOrders(w http.ResponseWriter, r *http.Request) {
	_, span := h.tracer.Start(r.Context(), "order-service.ListOrders")
	defer span.End()

	userID := r.URL.Query().Get("user_id")
	orders := h.store.ListOrders(userID)
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": orders, "total": len(orders)})
}

// --- internal helpers ---

type availabilityResponse struct {
	Price     float64  `json:"price"`
	Sizes     []string `json:"sizes"`
	Available bool     `json:"available"`
}

func (h *Handler) checkProductAvailability(ctx context.Context, productID string, qty int) (availabilityResponse, error) {
	ctx, span := h.tracer.Start(ctx, "order-service.checkProductAvailability",
		trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()

	body, _ := json.Marshal(map[string]int{"quantity": qty})
	req, _ := http.NewRequestWithContext(ctx,
		http.MethodPost,
		fmt.Sprintf("%s/products/%s/availability", h.productURL, productID),
		bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return availabilityResponse{}, fmt.Errorf("product service unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return availabilityResponse{}, fmt.Errorf("product service returned %d", resp.StatusCode)
	}
	var result availabilityResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return availabilityResponse{}, fmt.Errorf("decode availability response: %w", err)
	}
	return result, nil
}

func (h *Handler) stockAction(ctx context.Context, id string, quantity int, action, token string) (string, error) {
	ctx, span := h.tracer.Start(ctx, "order-service.stock."+action, trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]any{"action": action, "quantity": quantity, "token": token})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.productURL+"/products/"+id+"/reserve", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("stock %s: %s", action, resp.Status)
	}
	var data struct {
		Token string `json:"token"`
	}
	err = json.NewDecoder(resp.Body).Decode(&data)
	return data.Token, err
}

type paymentResponse struct {
	PaymentID string  `json:"payment_id"`
	Status    string  `json:"status"`
	Amount    float64 `json:"amount"`
}

func (h *Handler) callPaymentService(ctx context.Context, orderID, userID string, amount float64, scenario, percent string) (*paymentResponse, error) {
	ctx, span := h.tracer.Start(ctx, "order-service.callPaymentService",
		trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()

	body, _ := json.Marshal(map[string]interface{}{
		"order_id": orderID,
		"user_id":  userID,
		"amount":   amount,
	})
	req, _ := http.NewRequestWithContext(ctx,
		http.MethodPost,
		h.paymentURL+"/payments",
		bytes.NewReader(body))
	switch scenario {
	case "slow_db", "timeout", "payment_failure":
		req.Header.Set("X-Shop-Simulation", scenario)
		req.Header.Set("X-Failure-Percent", percent)
	}
	req.Header.Set("Content-Type", "application/json")
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("payment service unreachable: %w", err)
	}
	defer resp.Body.Close()

	var result paymentResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("invalid payment response: %w", err)
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("payment declined: %s", result.Status)
	}
	if result.Status != "success" || result.PaymentID == "" || math.Round(result.Amount*100) != math.Round(amount*100) {
		return nil, errors.New("payment confirmation did not match the order")
	}
	return &result, nil
}
