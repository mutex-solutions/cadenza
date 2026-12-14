// Package stats is the arithmetic behind the benchmarks: latency quantiles,
// the Mann-Whitney U test used to tell a real regression from noise, and the
// least-squares slope used to detect memory leaks. Pure functions, no I/O.
package stats

import (
	"math"
	"sort"
	"time"
)

// Summary describes a set of latency samples in milliseconds.
type Summary struct {
	N    int     `json:"n"`
	P50  float64 `json:"p50_ms"`
	P95  float64 `json:"p95_ms"`
	P99  float64 `json:"p99_ms"`
	Mean float64 `json:"mean_ms"`
	Max  float64 `json:"max_ms"`
}

// Summarize returns the quantiles of samples. An empty input gives a zero Summary.
func Summarize(samples []time.Duration) Summary {
	if len(samples) == 0 {
		return Summary{}
	}
	ms := make([]float64, len(samples))
	sum := 0.0
	for i, d := range samples {
		ms[i] = float64(d) / float64(time.Millisecond)
		sum += ms[i]
	}
	sort.Float64s(ms)
	return Summary{N: len(ms), P50: Quantile(ms, 0.50), P95: Quantile(ms, 0.95), P99: Quantile(ms, 0.99),
		Mean: sum / float64(len(ms)), Max: ms[len(ms)-1]}
}

// Quantile returns the q-quantile (0 ≤ q ≤ 1) of sorted values, interpolating
// linearly between the two nearest ranks (R's type 7, numpy's default).
// It returns NaN for no values.
func Quantile(sorted []float64, q float64) float64 {
	n := len(sorted)
	if n == 0 {
		return math.NaN()
	}
	q = math.Max(0, math.Min(1, q))
	pos := q * float64(n-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	frac := pos - float64(lo)
	return sorted[lo] + (sorted[hi]-sorted[lo])*frac
}

// Median returns the median of values, which need not be sorted.
func Median(values []float64) float64 {
	s := append([]float64(nil), values...)
	sort.Float64s(s)
	return Quantile(s, 0.5)
}
