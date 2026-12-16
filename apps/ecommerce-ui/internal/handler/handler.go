// Package handler serves the e-commerce UI pages and handles form submissions.
package handler

import (
	"encoding/json"
	"html/template"
	"math"
	"net/http"
	"net/mail"
	"regexp"
	"sort"
	"strconv"
	"strings"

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
	w.Header().Set("Cache-Control", "no-store")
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

func (h *Handler) Shop(w http.ResponseWriter, r *http.Request) {
	h.render(w, "shop.html", map[string]any{"Page": "shop"})
}
func (h *Handler) Orders(w http.ResponseWriter, r *http.Request) {
	h.render(w, "orders.html", map[string]any{"Page": "orders"})
}
func (h *Handler) Users(w http.ResponseWriter, r *http.Request) {
	h.render(w, "users.html", map[string]any{"Page": "users"})
}
func (h *Handler) Simulate(w http.ResponseWriter, r *http.Request) {
	components := h.client.ComponentStatuses(r.Context())
	h.render(w, "simulate.html", map[string]any{"Page": "simulate", "Components": components})
}

// APIComponents returns live status for every linked platform component.
func (h *Handler) APIComponents(w http.ResponseWriter, r *http.Request) {
	components := h.client.ComponentStatuses(r.Context())
	writeJSON(w, 200, components)
}

// Health
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"service": "ecommerce-ui", "status": "ok",
	})
}

func problem(w http.ResponseWriter, code int, message string) {
	writeJSON(w, code, map[string]string{"message": message})
}

func (h *Handler) APIProducts(w http.ResponseWriter, r *http.Request) {
	items, err := h.client.ListProducts()
	if err != nil {
		problem(w, 502, "The catalog is temporarily unavailable.")
		return
	}
	writeJSON(w, 200, items)
}

func (h *Handler) APIOrders(w http.ResponseWriter, r *http.Request) {
	items, err := h.client.ListOrders(r.URL.Query().Get("user_id"))
	if err != nil {
		problem(w, 502, "Could not load orders.")
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	writeJSON(w, 200, items)
}

func (h *Handler) APICreateUser(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		users, err := h.client.ListUsers()
		if err != nil {
			problem(w, 502, "Could not load accounts.")
			return
		}
		sort.Slice(users, func(i, j int) bool { return users[i].Name < users[j].Name })
		writeJSON(w, 200, users)
		return
	}
	if r.Method != http.MethodPost {
		problem(w, 405, "POST required.")
		return
	}
	name, email := strings.TrimSpace(r.PostFormValue("name")), strings.TrimSpace(r.PostFormValue("email"))
	addr, err := mail.ParseAddress(email)
	if name == "" || len(name) > 100 || len(email) > 254 || err != nil || addr.Address != email {
		problem(w, 422, "Enter your name and a valid email address.")
		return
	}
	user, err := h.client.CreateUser(name, email)
	if err != nil {
		problem(w, 502, "Could not create your account.")
		return
	}
	writeJSON(w, 201, user)
}

var userID = regexp.MustCompile("^u-[0-9]+$")

func (h *Handler) APIPlaceOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		problem(w, 405, "POST required.")
		return
	}
	field := func(key string) string { return strings.TrimSpace(r.PostFormValue(key)) }
	uid, pid := field("user_id"), field("product_id")
	qty, err := strconv.Atoi(field("quantity"))
	if !userID.MatchString(uid) || pid == "" || err != nil || qty < 1 || qty > 100 {
		problem(w, 422, "Check your account, product and quantity.")
		return
	}
	if _, err := h.client.GetUser(uid); err != nil {
		problem(w, 422, "Select an available account.")
		return
	}
	var delivery *proxy.Delivery
	if field("checkout") == "1" {
		delivery = &proxy.Delivery{Name: field("name"), Address: field("address"), City: field("city"), Postal: field("postal"), Country: field("country")}
		for _, value := range []string{delivery.Name, delivery.Address, delivery.City, delivery.Postal, delivery.Country} {
			if value == "" || len(value) > 180 {
				problem(w, 422, "Complete all delivery details.")
				return
			}
		}
	}
	amount, err := strconv.ParseFloat(field("amount"), 64)
	if err != nil || amount <= 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		problem(w, 422, "Check the order amount.")
		return
	}
	result, err := h.client.CreateOrder(uid, pid, qty, amount, field("size"), delivery)
	if err != nil {
		problem(w, 409, err.Error())
		return
	}
	writeJSON(w, 201, result)
}

// APISimulate runs a single test. Only the browser schedules repeated requests.
func (h *Handler) APISimulate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "POST required"})
		return
	}
	scenario := r.PostFormValue("scenario")
	var count, percent int
	var err error
	switch scenario {
	case "error_burst", "high_traffic":
		count, err = strconv.Atoi(r.PostFormValue("count"))
		if err != nil || count < 1 || count > 200 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "Enter a burst size from 1 to 200."})
			return
		}
	case "payment_failure":
		percent, err = strconv.Atoi(r.PostFormValue("percent"))
		if err != nil || percent < 0 || percent > 100 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "Enter a failure rate from 0 to 100."})
			return
		}
	case "normal", "slow_db", "slow_order", "slow_user", "slow_product", "timeout", "http_500":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "Select a valid simulation."})
		return
	}

	result, err := h.client.TriggerSimulation(r.Context(), scenario, count, percent)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": "Could not complete the request. Check the selected service."})
		return
	}
	writeJSON(w, http.StatusOK, result)
}
