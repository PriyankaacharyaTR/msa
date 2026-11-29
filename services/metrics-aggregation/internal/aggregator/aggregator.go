// Package aggregator computes statistical aggregations over metric time windows.
package aggregator

import (
	"sort"
)

// Stats holds computed statistics for a set of values.
type Stats struct {
	Count int64
	Sum   float64
	Min   float64
	Max   float64
	Avg   float64
	P95   float64
	P99   float64
}

// Compute calculates count, sum, min, max, average, P95 and P99 for values.
// Returns nil if values is empty.
func Compute(values []float64) *Stats {
	if len(values) == 0 {
		return nil
	}

	sorted := make([]float64, len(values))
	copy(sorted, values)
	sort.Float64s(sorted)

	n := len(sorted)
	stats := &Stats{
		Count: int64(n),
		Min:   sorted[0],
		Max:   sorted[n-1],
	}

	for _, v := range sorted {
		stats.Sum += v
	}
	stats.Avg = stats.Sum / float64(n)

	// Nearest-rank percentile: index = ceil(p/100 * n) - 1
	p95Idx := int(ceil(float64(95) * float64(n) / 100.0)) - 1
	if p95Idx < 0 {
		p95Idx = 0
	}
	if p95Idx >= n {
		p95Idx = n - 1
	}
	stats.P95 = sorted[p95Idx]

	p99Idx := int(ceil(float64(99) * float64(n) / 100.0)) - 1
	if p99Idx < 0 {
		p99Idx = 0
	}
	if p99Idx >= n {
		p99Idx = n - 1
	}
	stats.P99 = sorted[p99Idx]

	return stats
}

// ceil returns the smallest integer >= x, using float64 arithmetic.
func ceil(x float64) float64 {
	i := int(x)
	if float64(i) < x {
		return float64(i + 1)
	}
	return float64(i)
}
