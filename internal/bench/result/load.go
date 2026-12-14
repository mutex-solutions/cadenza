package result

import "github.com/mutex-solutions/cadenza/internal/bench/stats"

// Load is the capacity test: a ramp to the highest rate the server sustains
// with every action within its p99 budget, then twice that, then recovery.
type Load struct {
	ExpectedRPS     float64 `json:"expected_rps"`
	MaxSustainedRPS float64 `json:"max_sustained_rps"`
	Steps           []Step  `json:"steps"`
	Overload        Step    `json:"overload"`
	Recovery        Step    `json:"recovery"`
	// Graceful: under twice the sustained rate the server kept answering:
	// few errors and most of its sustained throughput, only slower.
	Graceful bool `json:"graceful"`
	// Recovered: back at the expected load, every action was within budget.
	Recovered bool `json:"recovered"`
}

// Step is one rate held for a while.
type Step struct {
	OfferedRPS  float64 `json:"offered_rps"`
	AchievedRPS float64 `json:"achieved_rps"`
	Requests    int     `json:"requests"`
	Errors      int     `json:"errors"`
	Dropped     int     `json:"dropped"`
	P99Ms       float64 `json:"p99_ms"`
	// Worst is the action furthest over (or closest to) its p99 budget.
	Worst      string  `json:"worst"`
	WorstRatio float64 `json:"worst_ratio"`
	OK         bool    `json:"ok"`
}

// Soak is a long run at a steady rate with the heap sampled after each GC.
type Soak struct {
	Seconds  float64       `json:"seconds"`
	RPS      float64       `json:"rps"`
	Requests int           `json:"requests"`
	Samples  []HeapSample  `json:"samples"`
	Fit      stats.Fit     `json:"fit"`
	Latency  stats.Summary `json:"latency"`
	// BytesPerRequest is the heap growth per request after warm-up.
	BytesPerRequest float64 `json:"bytes_per_request"`
	HeapStartMB     float64 `json:"heap_start_mb"`
	HeapEndMB       float64 `json:"heap_end_mb"`
	Leak            bool    `json:"leak"`
	// Degraded: the server fell behind (requests piled up) for a large part
	// of the soak, so it did not sustain the rate it sustained before.
	Degraded bool `json:"degraded"`
}

// HeapSample is the live heap after a GC, with the requests done so far and
// those still waiting for an answer.
type HeapSample struct {
	Requests int     `json:"requests"`
	InFlight int     `json:"in_flight"`
	HeapMB   float64 `json:"heap_mb"`
}
