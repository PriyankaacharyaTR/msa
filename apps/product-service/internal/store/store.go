// Package store provides in-memory product storage.
package store

import (
	"fmt"
	"sync"
	"time"
)

// Product represents a product in the catalogue.
type Product struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Price     float64 `json:"price"`
	Stock     int     `json:"stock"`
	CreatedAt time.Time `json:"created_at"`
}

// Store is a thread-safe in-memory product store.
type Store struct {
	mu       sync.RWMutex
	products map[string]*Product
}

// New creates a Store pre-seeded with sample products.
func New() *Store {
	s := &Store{products: make(map[string]*Product)}
	s.seed()
	return s
}

func (s *Store) seed() {
	for _, p := range []Product{
		{ID: "p-1", Name: "Wireless Headphones", Price: 79.99, Stock: 50},
		{ID: "p-2", Name: "Mechanical Keyboard", Price: 129.99, Stock: 30},
		{ID: "p-3", Name: "USB-C Hub", Price: 39.99, Stock: 100},
		{ID: "p-4", Name: "Webcam HD", Price: 59.99, Stock: 0}, // out of stock
	} {
		p.CreatedAt = time.Now()
		copy := p
		s.products[p.ID] = &copy
	}
}

// GetProduct looks up a product by ID, with optional slow-DB simulation.
func (s *Store) GetProduct(id string, slowDB bool) (*Product, error) {
	if slowDB {
		time.Sleep(2500 * time.Millisecond)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.products[id]
	if !ok {
		return nil, fmt.Errorf("product %q not found", id)
	}
	return p, nil
}

// CheckStock returns whether a product has sufficient stock.
func (s *Store) CheckStock(id string, qty int) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.products[id]
	if !ok {
		return false, fmt.Errorf("product %q not found", id)
	}
	return p.Stock >= qty, nil
}

// ReserveStock decrements product stock (simulating a reservation).
func (s *Store) ReserveStock(id string, qty int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.products[id]
	if !ok {
		return fmt.Errorf("product %q not found", id)
	}
	if p.Stock < qty {
		return fmt.Errorf("insufficient stock for product %q: have %d, need %d", id, p.Stock, qty)
	}
	p.Stock -= qty
	return nil
}

// ListProducts returns all products.
func (s *Store) ListProducts() []*Product {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Product, 0, len(s.products))
	for _, p := range s.products {
		out = append(out, p)
	}
	return out
}
