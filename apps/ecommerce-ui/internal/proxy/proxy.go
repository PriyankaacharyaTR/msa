// Package proxy provides typed HTTP client calls to the backend microservices.
package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Client calls the four e-commerce microservices.
type Client struct {
	userURL     string
	productURL  string
	orderURL    string
	paymentURL  string
	components  ComponentEndpoints
	http        *http.Client
}

func New(userURL, productURL, orderURL, paymentURL string, components ComponentEndpoints) *Client {
	return &Client{
		userURL:    userURL,
		productURL: productURL,
		orderURL:   orderURL,
		paymentURL: paymentURL,
		components: components,
		http:       &http.Client{Timeout: 15 * time.Second},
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
	Category    string   `json:"category"`
	Brand       string   `json:"brand"`
	Image       string   `json:"image"`
	ListPrice   float64  `json:"list_price"`
	Rating      float64  `json:"rating"`
	Reviews     int      `json:"reviews"`
	Description string   `json:"description"`
	Sizes       []string `json:"sizes"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Price       float64  `json:"price"`
	Stock       int      `json:"stock"`
}

type Order struct {
	CreatedAt  time.Time `json:"created_at"`
	Size       string    `json:"size,omitempty"`
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	ProductID  string    `json:"product_id"`
	Quantity   int       `json:"quantity"`
	TotalPrice float64   `json:"total_price"`
	Status     string    `json:"status"`
	TraceID    string    `json:"trace_id,omitempty"`
}

type Payment struct {
	ID      string  `json:"payment_id"`
	OrderID string  `json:"order_id"`
	Amount  float64 `json:"amount"`
	Status  string  `json:"status"`
}

type OrderResult struct {
	Order   Order   `json:"order"`
	Payment Payment `json:"payment"`
	TraceID string  `json:"trace_id"`
	Error   string  `json:"error,omitempty"`
}

// ---- users ------------------------------------------------------------------

func (c *Client) ListUsers() ([]User, error) {
	var resp struct {
		Data []User `json:"data"`
	}
	err := c.get(c.userURL+"/users", &resp)
	return resp.Data, err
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
	err := c.get(c.productURL+"/products", &resp)
	return resp.Data, err
}

func (c *Client) GetUser(id string) (*User, error) {
	var u User
	err := c.get(c.userURL+"/users/"+url.PathEscape(id), &u)
	return &u, err
}

type Delivery struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	City    string `json:"city"`
	Postal  string `json:"postal"`
	Country string `json:"country"`
}

// ---- orders -----------------------------------------------------------------

func (c *Client) CreateOrder(userID, productID string, qty int, amount float64, size string, delivery *Delivery) (*OrderResult, error) {
	var result OrderResult
	err := c.post(c.orderURL+"/orders", map[string]interface{}{
		"user_id":    userID,
		"product_id": productID,
		"quantity":   qty,
		"amount":     amount,
		"size":       size,
		"delivery":   delivery,
	}, &result)
	return &result, err
}

func (c *Client) ListOrders(userID string) ([]Order, error) {
	endpoint := c.orderURL + "/orders"
	if userID != "" {
		endpoint += "?user_id=" + url.QueryEscape(userID)
	}
	var resp struct {
		Data []Order `json:"data"`
	}
	err := c.get(endpoint, &resp)
	return resp.Data, err
}

// ---- payments ---------------------------------------------------------------

func (c *Client) ListPayments() ([]Payment, error) {
	var resp struct {
		Data []Payment `json:"data"`
	}
	err := c.get(c.paymentURL+"/payments", &resp)
	return resp.Data, err
}

// ---- helpers ----------------------------------------------------------------

func (c *Client) get(url string, dest interface{}) error {
	resp, err := c.http.Get(url)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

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

	if resp.StatusCode >= 400 {
		var errResp struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		json.Unmarshal(body, &errResp)
		if errResp.Message != "" {
			return fmt.Errorf("%s", errResp.Message)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	return json.Unmarshal(body, dest)
}
