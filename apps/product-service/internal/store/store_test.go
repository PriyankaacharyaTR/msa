package store

import (
	"fmt"
	"sync"
	"testing"
)

func TestConcurrentStockHolds(t *testing.T) {
	s := New()
	p, err := s.GetProduct("p-1", false)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	attempts := p.Stock * 2
	tokens := make(chan string, attempts)
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func(token string) {
			defer wg.Done()
			if s.ReserveStock(p.ID, 1, token) == nil {
				tokens <- token
			}
		}(fmt.Sprint(i))
	}
	wg.Wait()
	close(tokens)
	if len(tokens) != p.Stock {
		t.Fatalf("held %d, expected %d", len(tokens), p.Stock)
	}
	released := 0
	for token := range tokens {
		paid := released >= p.Stock/2
		if s.FinishHold("p-2", token, paid) == nil {
			t.Fatal("accepted wrong product")
		}
		if err := s.FinishHold(p.ID, token, paid); err != nil {
			t.Fatal(err)
		}
		if !paid {
			released++
		}
		if s.FinishHold(p.ID, token, false) == nil {
			t.Fatal("reused reservation")
		}
	}
	current, err := s.GetProduct(p.ID, false)
	if err != nil || current.Stock != released {
		t.Fatalf("expected %d returned units, got %+v, %v", released, current, err)
	}
}
