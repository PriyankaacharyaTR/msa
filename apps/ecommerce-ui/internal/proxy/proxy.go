// Package proxy provides typed HTTP client calls to the backend microservices.
package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client calls the four e-commerce microservices.
type Client struct {
	userURL    string
	productURL string
	orderURL   string
	paymentURL string
	http       *http.Client
}

func New(userURL, productURL, orderURL, paymentURL string) *Client {
	return &Client{
		userURL:    userURL,
		productURL: productURL,
		orderURL:   orderURL,
		paymentURL: paymentURL,
		http:       &http.Client{Timeout: 10 * time.Second},
	}
}

// ---- types ------------------------------------------------------------------

type User struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type Product struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
	Stock int     `json:"stock"`
}

type Order struct {
	ID         string  `json:"id"`
	UserID     string  `json:"user_id"`
	ProductID  string  `json:"product_id"`
	Quantity   int     `json:"quantity"`
	TotalPrice float64 `json:"total_price"`
	Status     string  `json:"status"`
	TraceID    string  `json:"trace_id,omitempty"`
}

type Payment struct {
	ID       string  `json:"payment_id"`
	OrderID  string  `json:"order_id"`
	Amount   float64 `json:"amount"`
	Status   string  `json:"status"`
}

type OrderResult struct {
	Order   Order   `json:"order"`
	Payment Payment `json:"payment"`
	TraceID string  `json:"trace_id"`
	Error   string  `json:"error,omitempty"`
}

type SimulateResult struct {
	Scenario string `json:"scenario"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

// ---- users ------------------------------------------------------------------

func (c *Client) ListUsers() ([]User, error) {
	var resp struct {
		Data []User `json:"data"`
	}
	return resp.Data, c.get(c.userURL+"/users", &resp)
}

func (c *Client) CreateUser(name, email string) (*User, error) {
	var u User
	return &u, c.post(c.userURL+"/users", map[string]string{"name": name, "email": email}, &u)
}

// ---- products ---------------------------------------------------------------

func (c *Client) ListProducts() ([]Product, error) {
	var resp struct {
		Data []Product `json:"data"`
	}
	return resp.Data, c.get(c.productURL+"/products", &resp)
}

// ---- orders -----------------------------------------------------------------

func (c *Client) CreateOrder(userID, productID string, qty int, amount float64) (*OrderResult, error) {
	var result OrderResult
	err := c.post(c.orderURL+"/orders", map[string]interface{}{
		"user_id":    userID,
		"product_id": productID,
		"quantity":   qty,
		"amount":     amount,
	}, &result)
	return &result, err
}

func (c *Client) ListOrders(userID string) ([]Order, error) {
	url := c.orderURL + "/orders"
	if userID != "" {
		url += "?user_id=" + userID
	}
	var resp struct {
		Data []Order `json:"data"`
	}
	return resp.Data, c.get(url, &resp)
}

// ---- payments ---------------------------------------------------------------

func (c *Client) ListPayments() ([]Payment, error) {
	var resp struct {
		Data []Payment `json:"data"`
	}
	return resp.Data, c.get(c.paymentURL+"/payments", &resp)
}

// ---- simulation -------------------------------------------------------------

func (c *Client) TriggerSimulation(scenario string, count int) (*SimulateResult, error) {
	var result SimulateResult
	err := c.post(c.paymentURL+"/simulate", map[string]interface{}{
		"scenario": scenario,
		"count":    count,
	}, &result)
	return &result, err
}

// ---- helpers ----------------------------------------------------------------

func (c *Client) get(url string, dest interface{}) error {
	resp, err := c.http.Get(url)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return json.Unmarshal(body, dest)
}

func (c *Client) post(url string, payload interface{}, dest interface{}) error {
	b, _ := json.Marshal(payload)
	resp, err := c.http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("POST %s: %w", url, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return json.Unmarshal(body, dest)
}
