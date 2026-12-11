// Package handler serves the e-commerce UI pages and handles form submissions.
package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"text/template"
	"time"

	"observability/ecommerce-ui/internal/proxy"
)

type Handler struct {
	client    *proxy.Client
	templates map[string]*template.Template
}

func New(client *proxy.Client, templates map[string]*template.Template) *Handler {
	return &Handler{client: client, templates: templates}
}

// ---- helpers ----------------------------------------------------------------

func (h *Handler) render(w http.ResponseWriter, name string, data map[string]interface{}) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	tmpl, ok := h.templates[name]
	if !ok {
		http.Error(w, "template not found: "+name, 500)
		return
	}
	if err := tmpl.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, "render error: "+err.Error(), 500)
	}
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// ---- pages ------------------------------------------------------------------

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/shop", http.StatusFound)
}

// Shop — product catalogue
func (h *Handler) Shop(w http.ResponseWriter, r *http.Request) {
	products, _ := h.client.ListProducts()
	users, _ := h.client.ListUsers()
	h.render(w, "shop.html", map[string]interface{}{
		"Page":     "shop",
		"Products": products,
		"Users":    users,
		"Now":      time.Now(),
	})
}

// Orders — order history
func (h *Handler) Orders(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	orders, _ := h.client.ListOrders(userID)
	users, _ := h.client.ListUsers()
	h.render(w, "orders.html", map[string]interface{}{
		"Page":          "orders",
		"Orders":        orders,
		"Users":         users,
		"SelectedUser":  userID,
		"Now":           time.Now(),
	})
}

// Users — user management
func (h *Handler) Users(w http.ResponseWriter, r *http.Request) {
	users, _ := h.client.ListUsers()
	h.render(w, "users.html", map[string]interface{}{
		"Page":  "users",
		"Users": users,
		"Now":   time.Now(),
	})
}

// Simulate — fault injection panel
func (h *Handler) Simulate(w http.ResponseWriter, r *http.Request) {
	h.render(w, "simulate.html", map[string]interface{}{
		"Page": "simulate",
		"Now":  time.Now(),
	})
}

// Health
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"service": "ecommerce-ui", "status": "ok",
	})
}

// ---- API actions (called by Datastar) ---------------------------------------

// APIPlaceOrder handles POST /api/order — places an order and returns the result HTML fragment.
func (h *Handler) APIPlaceOrder(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	userID := r.FormValue("user_id")
	productID := r.FormValue("product_id")
	qtyStr := r.FormValue("quantity")
	amountStr := r.FormValue("amount")

	qty, _ := strconv.Atoi(qtyStr)
	if qty <= 0 {
		qty = 1
	}
	amount, _ := strconv.ParseFloat(amountStr, 64)

	result, err := h.client.CreateOrder(userID, productID, qty, amount)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err != nil || result == nil {
		fmt.Fprintf(w, `<div class="toast toast-error">❌ Failed to place order: %s</div>`, err)
		return
	}
	if result.Order.Status == "confirmed" {
		fmt.Fprintf(w, `
<div class="toast toast-success">
  ✅ Order <strong>%s</strong> confirmed!<br>
  Payment <strong>%s</strong> — $%.2f<br>
  <span class="trace-pill">Trace: %s</span>
</div>`, result.Order.ID, result.Payment.ID, result.Payment.Amount, result.TraceID)
	} else {
		fmt.Fprintf(w, `
<div class="toast toast-error">
  ❌ Order <strong>%s</strong> failed — %s
</div>`, result.Order.ID, result.Error)
	}
}

// APICreateUser handles POST /api/users
func (h *Handler) APICreateUser(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	name := r.FormValue("name")
	email := r.FormValue("email")

	user, err := h.client.CreateUser(name, email)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err != nil || user == nil {
		fmt.Fprintf(w, `<div class="toast toast-error">❌ Failed: %s</div>`, err)
		return
	}
	fmt.Fprintf(w, `
<div class="toast toast-success">✅ User <strong>%s</strong> created (ID: %s)</div>
<tr class="user-row-new" id="user-%s">
  <td><span class="user-id">%s</span></td>
  <td>%s</td>
  <td>%s</td>
</tr>`, user.Name, user.ID, user.ID, user.ID, user.Name, user.Email)
}

// APISimulate handles POST /api/simulate
func (h *Handler) APISimulate(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	scenario := r.FormValue("scenario")
	countStr := r.FormValue("count")
	count, _ := strconv.Atoi(countStr)
	if count <= 0 {
		count = 30
	}

	result, err := h.client.TriggerSimulation(scenario, count)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err != nil {
		fmt.Fprintf(w, `<div class="toast toast-error">❌ Simulation failed: %s</div>`, err)
		return
	}
	fmt.Fprintf(w, `
<div class="toast toast-warning">
  🧪 <strong>%s</strong> triggered — %s<br>
  <small>Check the <a href="http://localhost:8085/alerts" target="_blank">Observability Dashboard</a> for alerts in ~30s</small>
</div>`, result.Scenario, result.Message)
}

// APIProducts returns product list as HTML fragment
func (h *Handler) APIProducts(w http.ResponseWriter, r *http.Request) {
	products, _ := h.client.ListProducts()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	for _, p := range products {
		stockClass := "in-stock"
		stockLabel := fmt.Sprintf("%d in stock", p.Stock)
		if p.Stock == 0 {
			stockClass = "out-of-stock"
			stockLabel = "Out of stock"
		}
		fmt.Fprintf(w, `
<div class="product-card" id="product-%s">
  <div class="product-badge %s">%s</div>
  <div class="product-emoji">📦</div>
  <h3 class="product-name">%s</h3>
  <div class="product-price">$%.2f</div>
  <div class="product-stock %s">%s</div>
  <button class="btn btn-primary btn-buy" data-product-id="%s"
    data-price="%.2f" data-name="%s"
    onclick="openOrderModal('%s','%.2f','%s')" %s>
    🛒 Buy Now
  </button>
</div>`, p.ID, stockClass, stockLabel, p.Name, p.Price, stockClass, stockLabel,
			p.ID, p.Price, p.Name, p.ID, p.Price, p.Name,
			func() string {
				if p.Stock == 0 {
					return "disabled"
				}
				return ""
			}())
	}
}
