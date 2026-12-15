// Package store provides in-memory product storage.
package store

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"
)

//go:embed catalog.json
var catalog []byte

// Product represents a product in the catalogue.
type Product struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Price       float64   `json:"price"`
	Stock       int       `json:"stock"`
	Category    string    `json:"category"`
	Brand       string    `json:"brand"`
	Image       string    `json:"image"`
	ListPrice   float64   `json:"list_price"`
	Rating      float64   `json:"rating"`
	Reviews     int       `json:"reviews"`
	Description string    `json:"description"`
	Sizes       []string  `json:"sizes"`
	CreatedAt   time.Time `json:"created_at"`
}

// Store is a thread-safe in-memory product store.
type Store struct {
	mu       sync.RWMutex
	products map[string]*Product
	holds    map[string]hold
}

// New creates a Store pre-seeded with sample products.
func New() *Store {
	s := &Store{products: make(map[string]*Product), holds: make(map[string]hold)}
	s.seed()
	return s
}

func (s *Store) seed() {
	var items []Product
	if err := json.Unmarshal(catalog, &items); err != nil {
		panic(err)
	}
	for _, p := range items {
		p.CreatedAt = time.Now()
		s.products[p.ID] = &p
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
	snapshot := *p
	return &snapshot, nil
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

type hold struct {
	product  string
	quantity int
}

// FinishHold releases the temporary reservation on failed payment, or commits it.
func (s *Store) FinishHold(id, token string, paid bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, ok := s.holds[token]
	if !ok || held.product != id {
		return fmt.Errorf("unknown reservation")
	}
	if !paid {
		s.products[id].Stock += held.quantity
	}
	delete(s.holds, token)
	return nil
}

// ReserveStock decrements product stock (simulating a reservation).
func (s *Store) ReserveStock(id string, qty int, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.products[id]
	if !ok {
		return fmt.Errorf("product %q not found", id)
	}
	if p.Stock < qty {
		return fmt.Errorf("insufficient stock for product %q: have %d, need %d", id, p.Stock, qty)
	}
	if qty < 1 {
		return fmt.Errorf("invalid quantity")
	}
	if token != "" {
		if _, ok := s.holds[token]; ok {
			return fmt.Errorf("duplicate reservation")
		}
		s.holds[token] = hold{id, qty}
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
		snapshot := *p
		out = append(out, &snapshot)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
