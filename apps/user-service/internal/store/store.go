// Package store provides in-memory user storage.
// In a real system this would be backed by a database; here it's a thread-safe
// map so the service has no external dependencies beyond the observability stack.
package store

import (
	"fmt"
	"sync"
	"time"
)

// User represents a registered user.
type User struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// Store is a thread-safe in-memory user store.
type Store struct {
	mu    sync.RWMutex
	users map[string]*User
	seq   int
}

// New creates a Store pre-seeded with a few users.
func New() *Store {
	s := &Store{users: make(map[string]*User)}
	s.seed()
	return s
}

func (s *Store) seed() {
	for _, u := range []User{
		{ID: "u-1", Name: "Alice Chen", Email: "alice@example.com", CreatedAt: time.Now()},
		{ID: "u-2", Name: "Bob Smith", Email: "bob@example.com", CreatedAt: time.Now()},
		{ID: "u-3", Name: "Carol White", Email: "carol@example.com", CreatedAt: time.Now()},
	} {
		copy := u
		s.users[u.ID] = &copy
	}
	s.seq = 3
}

// GetUser looks up a user by ID.
func (s *Store) GetUser(id string, slowDB bool) (*User, error) {
	if slowDB {
		time.Sleep(2500 * time.Millisecond) // simulate slow DB response
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	if !ok {
		return nil, fmt.Errorf("user %q not found", id)
	}
	return u, nil
}

// CreateUser adds a new user and returns its assigned ID.
func (s *Store) CreateUser(name, email string) (*User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	u := &User{
		ID:        fmt.Sprintf("u-%d", s.seq),
		Name:      name,
		Email:     email,
		CreatedAt: time.Now(),
	}
	s.users[u.ID] = u
	return u, nil
}

// ListUsers returns all users.
func (s *Store) ListUsers() []*User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*User, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, u)
	}
	return out
}
