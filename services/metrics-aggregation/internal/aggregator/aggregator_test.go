package aggregator_test

import (
	"math"
	"testing"

	"observability/metrics-aggregation/internal/aggregator"
)

func close(a, b, tol float64) bool {
	return math.Abs(a-b) < tol
}

func TestCompute_NilOnEmpty(t *testing.T) {
	if s := aggregator.Compute(nil); s != nil {
		t.Error("expected nil for empty input")
	}
	if s := aggregator.Compute([]float64{}); s != nil {
		t.Error("expected nil for empty slice")
	}
}

func TestCompute_SingleValue(t *testing.T) {
	s := aggregator.Compute([]float64{42.0})
	if s == nil {
		t.Fatal("expected non-nil stats")
	}
	if s.Count != 1 { t.Errorf("Count: got %d, want 1", s.Count) }
	if s.Min != 42.0 { t.Errorf("Min: got %v, want 42", s.Min) }
	if s.Max != 42.0 { t.Errorf("Max: got %v, want 42", s.Max) }
	if s.Avg != 42.0 { t.Errorf("Avg: got %v, want 42", s.Avg) }
	if s.P95 != 42.0 { t.Errorf("P95: got %v, want 42", s.P95) }
}

func TestCompute_BasicStats(t *testing.T) {
	values := []float64{10, 20, 30, 40, 50}
	s := aggregator.Compute(values)
	if s.Count != 5 { t.Errorf("Count: got %d, want 5", s.Count) }
	if s.Min != 10 { t.Errorf("Min: got %v, want 10", s.Min) }
	if s.Max != 50 { t.Errorf("Max: got %v, want 50", s.Max) }
	if !close(s.Avg, 30.0, 0.001) { t.Errorf("Avg: got %v, want 30", s.Avg) }
	if !close(s.Sum, 150.0, 0.001) { t.Errorf("Sum: got %v, want 150", s.Sum) }
}

func TestCompute_P95(t *testing.T) {
	// 100 values: 1..100 — P95 should be 95
	values := make([]float64, 100)
	for i := range values { values[i] = float64(i + 1) }
	s := aggregator.Compute(values)
	if s.P95 != 95.0 {
		t.Errorf("P95: got %v, want 95", s.P95)
	}
}

func TestCompute_P99(t *testing.T) {
	values := make([]float64, 100)
	for i := range values { values[i] = float64(i + 1) }
	s := aggregator.Compute(values)
	if s.P99 != 99.0 {
		t.Errorf("P99: got %v, want 99", s.P99)
	}
}

func TestCompute_UnsortedInput(t *testing.T) {
	values := []float64{50, 10, 30, 20, 40}
	s := aggregator.Compute(values)
	if s.Min != 10 { t.Errorf("Min: got %v, want 10", s.Min) }
	if s.Max != 50 { t.Errorf("Max: got %v, want 50", s.Max) }
}

func TestCompute_NegativeValues(t *testing.T) {
	values := []float64{-10, -5, 0, 5, 10}
	s := aggregator.Compute(values)
	if s.Min != -10 { t.Errorf("Min: got %v, want -10", s.Min) }
	if s.Max != 10  { t.Errorf("Max: got %v, want 10", s.Max) }
	if !close(s.Avg, 0.0, 0.001) { t.Errorf("Avg: got %v, want 0", s.Avg) }
}
