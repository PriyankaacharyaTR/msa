// Package store provides in-memory order storage.
package store

import (
	"fmt"
	"sync"
	"time"
)

// OrderStatus represents the lifecycle status of an order.
type OrderStatus string

const (
	StatusPending   OrderStatus = "pending"
	StatusConfirmed OrderStatus = "confirmed"
	StatusFailed    OrderStatus = "failed"
	StatusCancelled OrderStatus = "cancelled"
)

// Delivery is kept with the order but excluded from public order listings.
type Delivery struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	City    string `json:"city"`
	Postal  string `json:"postal"`
	Country string `json:"country"`
}

// Order represents a customer order.
type Order struct {
	ID         string      `json:"id"`
	UserID     string      `json:"user_id"`
	ProductID  string      `json:"product_id"`
	Quantity   int         `json:"quantity"`
	Size       string      `json:"size,omitempty"`
	Delivery   *Delivery   `json:"-"`
	TotalPrice float64     `json:"total_price"`
	Status     OrderStatus `json:"status"`
	TraceID    string      `json:"trace_id,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

// Store is a thread-safe in-memory order store.
type Store struct {
	mu     sync.RWMutex
	orders map[string]*Order
	seq    int
}

// New creates an empty order store.
func New() *Store {
	return &Store{orders: make(map[string]*Order)}
}

// CreateOrder creates a new pending order.
func (s *Store) CreateOrder(userID, productID string, qty int, price float64, traceID string, slowDB bool, size string, delivery *Delivery) (*Order, error) {
	if slowDB {
		time.Sleep(2500 * time.Millisecond)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	o := &Order{
		ID:         fmt.Sprintf("ord-%d", s.seq),
		UserID:     userID,
		ProductID:  productID,
		Quantity:   qty,
		TotalPrice: price,
		Size:       size,
		Delivery:   delivery,
		Status:     StatusPending,
		TraceID:    traceID,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	s.orders[o.ID] = o
	return o, nil
}

// UpdateStatus changes an order's status.
func (s *Store) UpdateStatus(orderID string, status OrderStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[orderID]
	if !ok {
		return fmt.Errorf("order %q not found", orderID)
	}
	o.Status = status
	o.UpdatedAt = time.Now()
	return nil
}

// GetOrder looks up an order by ID.
func (s *Store) GetOrder(id string) (*Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.orders[id]
	if !ok {
		return nil, fmt.Errorf("order %q not found", id)
	}
	snapshot := *o
	return &snapshot, nil
}

// ListOrders returns all orders, optionally filtered by userID.
func (s *Store) ListOrders(userID string) []*Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []*Order{}
	for _, o := range s.orders {
		if userID == "" || o.UserID == userID {
			snapshot := *o
			out = append(out, &snapshot)
		}
	}
	return out
}
