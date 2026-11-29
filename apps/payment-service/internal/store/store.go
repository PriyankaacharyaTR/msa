// Package store provides in-memory payment storage.
package store

import (
	"fmt"
	"sync"
	"time"
)

// PaymentStatus represents the lifecycle of a payment.
type PaymentStatus string

const (
	StatusPending  PaymentStatus = "pending"
	StatusSuccess  PaymentStatus = "success"
	StatusFailed   PaymentStatus = "failed"
	StatusRefunded PaymentStatus = "refunded"
)

// Payment represents a payment transaction.
type Payment struct {
	ID        string        `json:"payment_id"`
	OrderID   string        `json:"order_id"`
	UserID    string        `json:"user_id"`
	Amount    float64       `json:"amount"`
	Status    PaymentStatus `json:"status"`
	FailReason string       `json:"fail_reason,omitempty"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

// Store is a thread-safe in-memory payment store.
type Store struct {
	mu       sync.RWMutex
	payments map[string]*Payment
	seq      int
}

// New creates an empty payment store.
func New() *Store {
	return &Store{payments: make(map[string]*Payment)}
}

// RecordPayment creates a payment record and returns it.
func (s *Store) RecordPayment(orderID, userID string, amount float64, status PaymentStatus, failReason string) *Payment {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	p := &Payment{
		ID:         fmt.Sprintf("pay-%d", s.seq),
		OrderID:    orderID,
		UserID:     userID,
		Amount:     amount,
		Status:     status,
		FailReason: failReason,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	s.payments[p.ID] = p
	return p
}

// GetPayment looks up a payment by ID.
func (s *Store) GetPayment(id string) (*Payment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.payments[id]
	if !ok {
		return nil, fmt.Errorf("payment %q not found", id)
	}
	return p, nil
}

// ListPayments returns payments, optionally filtered by orderID.
func (s *Store) ListPayments(orderID string) []*Payment {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []*Payment{}
	for _, p := range s.payments {
		if orderID == "" || p.OrderID == orderID {
			out = append(out, p)
		}
	}
	return out
}
